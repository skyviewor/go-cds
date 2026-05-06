package cds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Result struct {
	client  *Client
	reply   taskReply
	deleted bool
	modern  bool

	monitorURL string
	resultsURL string
}

func (r *Result) Reply() taskReply {
	return r.reply
}

func (r *Result) ContentLength() (int64, error) {
	return strconv.ParseInt(r.reply.ContentLength.String(), 10, 64)
}

func (r *Result) ContentType() string {
	return r.reply.ContentType
}

func (r *Result) Location() string {
	if strings.HasPrefix(r.reply.Location, "http://") || strings.HasPrefix(r.reply.Location, "https://") {
		return r.reply.Location
	}
	base, err := url.Parse(strings.TrimRight(r.client.baseURL, "/") + "/")
	if err != nil {
		return strings.TrimRight(r.client.baseURL, "/") + "/" + strings.TrimLeft(r.reply.Location, "/")
	}
	ref, err := url.Parse(r.reply.Location)
	if err != nil {
		return strings.TrimRight(r.client.baseURL, "/") + "/" + strings.TrimLeft(r.reply.Location, "/")
	}
	return base.ResolveReference(ref).String()
}

func (r *Result) Download(ctx context.Context, target string) (string, error) {
	if r.modern && r.reply.Location == "" {
		if err := r.fetchModernResults(ctx, true); err != nil {
			return "", err
		}
	}
	size, err := r.ContentLength()
	if err != nil {
		return "", err
	}
	if target == "" {
		target = filepath.Base(r.Location())
	}

	r.client.info("downloading %s to %s (%s)", r.Location(), target, bytesToString(size))
	start := time.Now()

	mode := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	var total int64
	sleep := minDuration(10*time.Second, r.client.sleepMax)

	for tries := 0; tries < r.client.retryMax; tries++ {
		req, err := r.client.newRequest(ctx, http.MethodGet, r.Location(), nil)
		if err != nil {
			return "", err
		}
		if total > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", total))
		}

		resp, err := r.client.do(req)
		if err != nil {
			r.client.warning("download interrupted: %v", err)
		} else {
			err = func() error {
				defer resp.Body.Close()
				file, err := os.OpenFile(target, mode, 0o644)
				if err != nil {
					return err
				}
				defer file.Close()

				n, err := io.Copy(file, resp.Body)
				total += n
				return err
			}()
			if err == nil && total >= size {
				elapsed := time.Since(start)
				if elapsed > 0 {
					r.client.info("download rate %s/s", bytesToString(int64(float64(size)/elapsed.Seconds())))
				}
				return target, nil
			}
		}

		r.client.warning("download incomplete, downloaded %d byte(s) out of %d", total, size)
		if err := sleepContext(ctx, sleep); err != nil {
			return "", err
		}
		sleep = minDuration(time.Duration(float64(sleep)*1.5), r.client.sleepMax)
		mode = os.O_CREATE | os.O_WRONLY | os.O_APPEND

		info, statErr := os.Stat(target)
		if statErr == nil {
			total = info.Size()
		}
		r.client.warning("resuming download at byte %d", total)
	}

	return "", fmt.Errorf("download failed: downloaded %d byte(s) out of %d", total, size)
}

func (r *Result) Check(ctx context.Context) (*http.Response, error) {
	req, err := r.client.newRequest(ctx, http.MethodHead, r.Location(), nil)
	if err != nil {
		return nil, err
	}
	return r.client.do(req)
}

func (r *Result) Update(ctx context.Context, requestID string) error {
	if r.modern {
		return r.updateModern(ctx)
	}
	if requestID == "" {
		requestID = r.reply.RequestID
	}
	req, err := r.client.newRequest(ctx, http.MethodGet, r.client.baseURL+"/tasks/"+requestID, nil)
	if err != nil {
		return err
	}
	resp, err := r.client.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := checkHTTPError(resp); err != nil {
		return err
	}
	return json.NewDecoder(resp.Body).Decode(&r.reply)
}

func (r *Result) Delete(ctx context.Context) error {
	if r.deleted || r.reply.RequestID == "" {
		return nil
	}
	if r.modern {
		req, err := r.client.newRequest(ctx, http.MethodDelete, r.monitorURL, nil)
		if err != nil {
			return err
		}
		resp, err := r.client.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		r.deleted = true
		return nil
	}
	req, err := r.client.newRequest(ctx, http.MethodDelete, r.client.baseURL+"/tasks/"+r.reply.RequestID, nil)
	if err != nil {
		return err
	}
	resp, err := r.client.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		r.client.warning("delete %s returned %s", r.reply.RequestID, resp.Status)
	}
	r.deleted = true
	return nil
}

func bytesToString(n int64) string {
	units := []string{"", "K", "M", "G", "T", "P"}
	value := float64(n)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%g%s", float64(int(value*10+0.5))/10, units[unit])
}

func (r *Result) updateModern(ctx context.Context) error {
	job, err := r.getModernJob(ctx)
	if err != nil {
		return err
	}
	r.reply.State = mapModernState(job.Status)
	if r.reply.RequestID == "" {
		r.reply.RequestID = path.Base(r.monitorURL)
	}
	return nil
}

func (r *Result) fetchModernResults(ctx context.Context, wait bool) error {
	sleep := time.Second
	for {
		job, err := r.getModernJob(ctx)
		if err != nil {
			return err
		}
		state := mapModernState(job.Status)
		if state != r.reply.State {
			r.client.info("request is %s", state)
		}
		r.reply.State = state
		if r.reply.RequestID == "" {
			r.reply.RequestID = path.Base(r.monitorURL)
		}

		switch job.Status {
		case "successful":
			resultsURL := findLink(job.Links, "results")
			if resultsURL == "" {
				resultsURL = r.monitorURL + "/results"
			}
			r.resultsURL = resolveURL(r.monitorURL, resultsURL)
			return r.getModernResults(ctx)
		case "accepted", "running":
			if !wait {
				return nil
			}
			if err := sleepContext(ctx, sleep); err != nil {
				return err
			}
			sleep = minDuration(time.Duration(float64(sleep)*1.5), r.client.sleepMax)
		case "failed", "dismissed", "deleted":
			return errors.New(strings.TrimSpace(strings.Join([]string{job.Title, job.Message, job.Detail}, ": ")))
		default:
			return fmt.Errorf("unknown API state [%s]", job.Status)
		}
	}
}

func (r *Result) getModernJob(ctx context.Context) (*modernJobResponse, error) {
	req, err := r.client.newRequest(ctx, http.MethodGet, r.monitorURL, nil)
	if err != nil {
		return nil, err
	}
	q := req.URL.Query()
	q.Set("log", "true")
	q.Set("request", "true")
	req.URL.RawQuery = q.Encode()

	resp, err := r.client.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var job modernJobResponse
	if err := json.Unmarshal(body, &job); err != nil {
		return nil, err
	}
	if err := checkModernError(resp.StatusCode, job.Title, job.Message, job.Detail); err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *Result) getModernResults(ctx context.Context) error {
	req, err := r.client.newRequest(ctx, http.MethodGet, r.resultsURL, nil)
	if err != nil {
		return err
	}
	resp, err := r.client.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var results modernResultsResponse
	if err := json.Unmarshal(body, &results); err != nil {
		return err
	}
	if err := checkModernError(resp.StatusCode, results.Title, results.Message, results.Detail); err != nil {
		return err
	}
	r.reply.Location = resolveURL(resp.Request.URL.String(), results.Asset.Value.Href)
	r.reply.ContentType = results.Asset.Value.Type
	r.reply.ContentLength = json.Number(strconv.FormatInt(results.Asset.Value.FileSize, 10))
	r.reply.State = "completed"
	return nil
}
