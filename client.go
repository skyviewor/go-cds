package cds

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

type Logger interface {
	Printf(format string, v ...any)
}

type Option func(*Client) error

type Client struct {
	baseURL           string
	key               string
	verifyTLS         bool
	verifyTLSSet      bool
	timeout           time.Duration
	progress          bool
	deleteOnFinalize  bool
	retryMax          int
	sleepMax          time.Duration
	waitUntilComplete bool
	fullStack         bool
	metadata          any
	forget            bool
	logger            Logger
	httpClient        *http.Client
	lastState         string
}

type taskReply struct {
	RequestID     string         `json:"request_id"`
	State         string         `json:"state"`
	Location      string         `json:"location"`
	ContentLength json.Number    `json:"content_length"`
	ContentType   string         `json:"content_type"`
	Result        any            `json:"result"`
	Error         *taskError     `json:"error"`
	Context       map[string]any `json:"context"`
	Message       string         `json:"message"`
}

type taskError struct {
	Message string         `json:"message"`
	Reason  string         `json:"reason"`
	Context map[string]any `json:"context"`
}

func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		timeout:           60 * time.Second,
		progress:          true,
		deleteOnFinalize:  true,
		retryMax:          500,
		sleepMax:          120 * time.Second,
		waitUntilComplete: true,
		verifyTLS:         true,
		logger:            log.New(os.Stderr, "cds: ", log.LstdFlags),
	}
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}

	var verify *bool
	if c.verifyTLSSet {
		verify = boolPtr(c.verifyTLS)
	}
	cfg, err := resolveConfig(c.baseURL, c.key, verify)
	if err != nil {
		return nil, err
	}
	c.baseURL = strings.TrimRight(cfg.URL, "/")
	c.key = cfg.Key
	c.verifyTLS = cfg.Verify

	if c.retryMax < 1 {
		c.retryMax = 1
	}

	if c.httpClient == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: !c.verifyTLS}
		c.httpClient = &http.Client{
			Timeout:   c.timeout,
			Transport: transport,
		}
	}

	c.debug("client initialized: url=%s timeout=%s retry_max=%d wait_until_complete=%t", c.baseURL, c.timeout, c.retryMax, c.waitUntilComplete)
	return c, nil
}

func WithBaseURL(url string) Option {
	return func(c *Client) error {
		c.baseURL = url
		return nil
	}
}

func WithAPIKey(key string) Option {
	return func(c *Client) error {
		c.key = key
		return nil
	}
}

func WithVerifyTLS(verify bool) Option {
	return func(c *Client) error {
		c.verifyTLS = verify
		c.verifyTLSSet = true
		return nil
	}
}

func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) error {
		c.timeout = timeout
		return nil
	}
}

func WithLogger(logger Logger) Option {
	return func(c *Client) error {
		c.logger = logger
		return nil
	}
}

func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) error {
		c.httpClient = client
		return nil
	}
}

func WithRetryMax(n int) Option {
	return func(c *Client) error {
		c.retryMax = n
		return nil
	}
}

func WithSleepMax(d time.Duration) Option {
	return func(c *Client) error {
		c.sleepMax = d
		return nil
	}
}

func WithWaitUntilComplete(wait bool) Option {
	return func(c *Client) error {
		c.waitUntilComplete = wait
		return nil
	}
}

func WithDeleteOnFinalize(delete bool) Option {
	return func(c *Client) error {
		c.deleteOnFinalize = delete
		return nil
	}
}

func WithProgress(progress bool) Option {
	return func(c *Client) error {
		c.progress = progress
		return nil
	}
}

func WithMetadata(metadata any) Option {
	return func(c *Client) error {
		c.metadata = metadata
		return nil
	}
}

func WithForget(forget bool) Option {
	return func(c *Client) error {
		c.forget = forget
		return nil
	}
}

func WithFullStack(full bool) Option {
	return func(c *Client) error {
		c.fullStack = full
		return nil
	}
}

func (c *Client) Retrieve(ctx context.Context, name string, request any, target ...string) (*Result, error) {
	if c.usesModernAPI() {
		return c.retrieveModern(ctx, name, request, target...)
	}
	reply, err := c.api(ctx, http.MethodPost, c.resourceURL(name), request)
	if err != nil {
		return nil, err
	}
	if len(target) > 1 {
		return nil, errors.New("retrieve accepts at most one target path")
	}
	if len(target) == 1 {
		if _, err := reply.Download(ctx, target[0]); err != nil {
			return nil, err
		}
	}
	return reply, nil
}

func (c *Client) Service(ctx context.Context, name string, args []any, kwargs map[string]any, mimicUI bool) (*Result, error) {
	c.deleteOnFinalize = false
	serviceName := strings.ReplaceAll(name, ".", "/")
	request := map[string]any{
		"args":   args,
		"kwargs": kwargs,
	}
	if mimicUI {
		request = kwargs
	}
	if c.metadata != nil {
		request["_cds_metadata"] = c.metadata
	}
	reply, err := c.api(ctx, http.MethodPut, c.baseURL+"/tasks/services/"+serviceName+"/clientid-"+randomID(), request)
	if err != nil {
		return nil, err
	}
	return reply, nil
}

func (c *Client) Workflow(ctx context.Context, code string, args []any, kwargs map[string]any, workflowName string) (*Result, error) {
	if workflowName == "" {
		workflowName = "application"
	}
	params := map[string]any{
		"code":          code,
		"args":          args,
		"kwargs":        kwargs,
		"workflow_name": workflowName,
	}
	return c.Service(ctx, "tool.toolbox.orchestrator.run_workflow", []any{params}, map[string]any{}, false)
}

func (c *Client) Status(ctx context.Context) (map[string]any, error) {
	req, err := c.newRequest(ctx, http.MethodGet, c.baseURL+"/status.json", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := checkHTTPError(resp); err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) Download(ctx context.Context, results any, targets []string) (any, error) {
	return c.download(ctx, results, &targets)
}

func (c *Client) download(ctx context.Context, results any, targets *[]string) (any, error) {
	switch v := results.(type) {
	case *Result:
		target := popTarget(targets)
		return v.Download(ctx, target)
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			downloaded, err := c.download(ctx, item, targets)
			if err != nil {
				return nil, err
			}
			out = append(out, downloaded)
		}
		return out, nil
	case map[string]any:
		if _, ok := v["location"]; ok {
			reply := taskReply{
				Location:    fmt.Sprint(v["location"]),
				ContentType: fmt.Sprint(v["contentType"]),
			}
			reply.ContentLength = json.Number(fmt.Sprint(v["contentLength"]))
			target := popTarget(targets)
			return (&Result{client: c, reply: reply}).Download(ctx, target)
		}
		out := make(map[string]any, len(v))
		for key, item := range v {
			downloaded, err := c.download(ctx, item, targets)
			if err != nil {
				return nil, err
			}
			out[key] = downloaded
		}
		return out, nil
	default:
		return results, nil
	}
}

func (c *Client) Remote(ctx context.Context, rawURL string) (*Result, error) {
	req, err := c.newRequest(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := checkHTTPError(resp); err != nil {
		return nil, err
	}
	return &Result{
		client: c,
		reply: taskReply{
			Location:      rawURL,
			ContentType:   resp.Header.Get("Content-Type"),
			ContentLength: json.Number(resp.Header.Get("Content-Length")),
		},
	}, nil
}

func (c *Client) api(ctx context.Context, method, rawURL string, request any) (*Result, error) {
	c.logStatus(ctx)
	c.info("sending request to %s", rawURL)

	resp, body, err := c.doJSON(ctx, method, rawURL, request)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var reply taskReply
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("decode api response: %w", err)
	}

	if err := checkReplyError(resp, reply); err != nil {
		return nil, err
	}
	if c.forget {
		return nil, nil
	}

	result := &Result{client: c, reply: reply}
	if !c.waitUntilComplete {
		return result, nil
	}

	sleep := time.Second
	for {
		reply = result.reply
		if reply.State != c.lastState {
			c.info("request is %s", reply.State)
			c.lastState = reply.State
		}

		switch reply.State {
		case "completed":
			return result, nil
		case "queued", "running":
			if err := sleepContext(ctx, sleep); err != nil {
				return nil, err
			}
			sleep = minDuration(time.Duration(float64(sleep)*1.5), c.sleepMax)
			if err := result.Update(ctx, ""); err != nil {
				return nil, err
			}
		case "failed":
			return nil, buildTaskFailure(reply, c.fullStack)
		default:
			return nil, fmt.Errorf("unknown API state [%s]", reply.State)
		}
	}
}

func (c *Client) doJSON(ctx context.Context, method, rawURL string, payload any) (*http.Response, []byte, error) {
	var body io.Reader
	if payload != nil {
		buf, err := json.Marshal(payload)
		if err != nil {
			return nil, nil, err
		}
		body = bytes.NewReader(buf)
		c.debug("%s %s %s", method, rawURL, string(buf))
	}
	req, err := c.newRequest(ctx, method, rawURL, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.do(req)
	if err != nil {
		return nil, nil, err
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		resp.Body.Close()
		return nil, nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp, data, nil
}

func (c *Client) do(req *http.Request) (*http.Response, error) {
	var lastErr error
	for tries := 1; tries <= c.retryMax; tries++ {
		resp, err := c.httpClient.Do(req.Clone(req.Context()))
		if err == nil && !retriableStatus(resp.StatusCode) {
			return resp, nil
		}

		if err != nil {
			lastErr = err
			c.warning("connection error: [%v]. Attempt %d of %d.", err, tries, c.retryMax)
		} else {
			lastErr = fmt.Errorf("http error: [%d %s]", resp.StatusCode, resp.Status)
			c.warning("http error: [%d %s]. Attempt %d of %d.", resp.StatusCode, resp.Status, tries, c.retryMax)
			resp.Body.Close()
		}

		if tries == c.retryMax {
			break
		}
		c.warning("retrying in %s", c.sleepMax)
		if err := sleepContext(req.Context(), c.sleepMax); err != nil {
			return nil, err
		}
		c.info("retrying now...")
	}
	return nil, fmt.Errorf("could not connect: %w", lastErr)
}

func (c *Client) newRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	if strings.Contains(c.key, ":") {
		user, pass, _ := strings.Cut(c.key, ":")
		req.SetBasicAuth(user, pass)
	} else {
		req.Header.Set("PRIVATE-TOKEN", c.key)
	}
	req.Header.Set("User-Agent", "go-cds/0.1.0")
	return req, nil
}

func (c *Client) resourceURL(name string) string {
	escaped := url.PathEscape(name)
	escaped = strings.ReplaceAll(escaped, "%2F", "/")
	return c.baseURL + "/resources/" + escaped
}

func (c *Client) logStatus(ctx context.Context) {
	status, err := c.Status(ctx)
	if err != nil {
		return
	}
	for _, key := range []string{"info", "warning"} {
		values, ok := status[key]
		if !ok {
			continue
		}
		switch items := values.(type) {
		case []any:
			for _, item := range items {
				if key == "info" {
					c.info("%v", item)
				} else {
					c.warning("%v", item)
				}
			}
		default:
			if key == "info" {
				c.info("%v", items)
			} else {
				c.warning("%v", items)
			}
		}
	}
}

func (c *Client) info(format string, v ...any) {
	if c.logger != nil {
		c.logger.Printf("INFO "+format, v...)
	}
}

func (c *Client) warning(format string, v ...any) {
	if c.logger != nil {
		c.logger.Printf("WARN "+format, v...)
	}
}

func (c *Client) debug(format string, v ...any) {
	if c.logger != nil {
		c.logger.Printf("DEBUG "+format, v...)
	}
}

func checkReplyError(resp *http.Response, reply taskReply) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if reply.Message == "" {
		return checkHTTPError(resp)
	}
	if terms, ok := reply.Context["required_terms"].([]any); ok && len(terms) > 0 {
		parts := []string{reply.Message}
		for _, term := range terms {
			item, ok := term.(map[string]any)
			if !ok {
				continue
			}
			parts = append(parts, fmt.Sprintf("accept terms of '%v' at %v", item["title"], item["url"]))
		}
		return errors.New(strings.Join(parts, ". "))
	}
	return errors.New(reply.Message)
}

func checkHTTPError(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return fmt.Errorf("unexpected status: %s", resp.Status)
}

func buildTaskFailure(reply taskReply, fullStack bool) error {
	if reply.Error == nil {
		return errors.New("request failed")
	}
	var lines []string
	if reply.Error.Message != "" {
		lines = append(lines, reply.Error.Message)
	}
	if reply.Error.Reason != "" {
		lines = append(lines, reply.Error.Reason)
	}
	if traceRaw, ok := reply.Error.Context["traceback"].(string); ok {
		for _, line := range strings.Split(traceRaw, "\n") {
			if strings.TrimSpace(line) == "" && !fullStack {
				break
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			lines = append(lines, line)
		}
	}
	return errors.New(strings.Join(lines, ". "))
}

func retriableStatus(code int) bool {
	switch code {
	case http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		http.StatusTooManyRequests,
		http.StatusRequestTimeout:
		return true
	default:
		return false
	}
}

func boolPtr(v bool) *bool {
	return &v
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func randomID() string {
	return strings.ReplaceAll(path.Base(time.Now().Format("20060102150405.000000000")), ".", "")
}

func (c *Client) usesModernAPI() bool {
	return !strings.Contains(c.key, ":")
}

type modernLink struct {
	Href string `json:"href"`
	Rel  string `json:"rel"`
}

type modernJobResponse struct {
	Status   string       `json:"status"`
	Message  string       `json:"message"`
	Detail   string       `json:"detail"`
	Title    string       `json:"title"`
	Process  string       `json:"processID"`
	Links    []modernLink `json:"links"`
	Metadata struct {
		Log []any `json:"log"`
	} `json:"metadata"`
}

type modernResultsResponse struct {
	Message string       `json:"message"`
	Detail  string       `json:"detail"`
	Title   string       `json:"title"`
	Asset   modernAsset  `json:"asset"`
	Links   []modernLink `json:"links"`
}

type modernAsset struct {
	Value struct {
		Type     string `json:"type"`
		Href     string `json:"href"`
		FileSize int64  `json:"file:size"`
	} `json:"value"`
}

func (c *Client) retrieveModern(ctx context.Context, name string, request any, target ...string) (*Result, error) {
	if len(target) > 1 {
		return nil, errors.New("retrieve accepts at most one target path")
	}
	inputs, err := normalizeModernRequest(request)
	if err != nil {
		return nil, err
	}

	endpoint := c.baseURL + "/retrieve/v1/processes/" + url.PathEscape(name) + "/execution"
	payload := map[string]any{"inputs": inputs}
	c.info("sending request to %s", endpoint)

	resp, body, err := c.doJSON(ctx, http.MethodPost, endpoint, payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var job modernJobResponse
	if err := json.Unmarshal(body, &job); err != nil {
		return nil, fmt.Errorf("decode modern API response: %w", err)
	}
	if err := checkModernError(resp.StatusCode, job.Title, job.Message, job.Detail); err != nil {
		return nil, err
	}

	monitorURL := findLink(job.Links, "monitor")
	if monitorURL == "" {
		return nil, errors.New("modern API response missing monitor link")
	}
	monitorURL = resolveURL(resp.Request.URL.String(), monitorURL)

	result := &Result{
		client:     c,
		modern:     true,
		monitorURL: monitorURL,
		reply: taskReply{
			RequestID: path.Base(monitorURL),
			State:     mapModernState(job.Status),
		},
	}

	if c.waitUntilComplete {
		if err := result.fetchModernResults(ctx, true); err != nil {
			return nil, err
		}
	}
	if len(target) == 1 {
		if _, err := result.Download(ctx, target[0]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func normalizeModernRequest(request any) (map[string]any, error) {
	raw, err := toMap(request)
	if err != nil {
		return nil, err
	}
	normalized := make(map[string]any, len(raw)+2)
	for k, v := range raw {
		normalized[k] = v
	}

	if format, ok := normalized["format"]; ok {
		if _, exists := normalized["data_format"]; !exists {
			normalized["data_format"] = format
		}
		delete(normalized, "format")
	}
	if _, exists := normalized["download_format"]; !exists {
		normalized["download_format"] = "unarchived"
	}

	if dateValue, ok := normalized["date"]; ok {
		if _, hasYear := normalized["year"]; !hasYear {
			years, months, days, err := convertLegacyDate(dateValue)
			if err != nil {
				return nil, err
			}
			normalized["year"] = years
			normalized["month"] = months
			normalized["day"] = days
		}
		delete(normalized, "date")
	}

	for key, value := range normalized {
		if shouldWrapModernValue(key, value) {
			normalized[key] = []string{fmt.Sprint(value)}
		}
	}
	return normalized, nil
}

func toMap(request any) (map[string]any, error) {
	switch v := request.(type) {
	case map[string]any:
		return v, nil
	default:
		buf, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var out map[string]any
		if err := json.Unmarshal(buf, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
}

func convertLegacyDate(value any) ([]string, []string, []string, error) {
	dates, err := expandDates(value)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(dates) == 0 {
		return nil, nil, nil, errors.New("date request is empty")
	}
	yearsSet := map[string]struct{}{}
	monthsSet := map[string]struct{}{}
	daysSet := map[string]struct{}{}
	dateSet := map[string]struct{}{}
	for _, d := range dates {
		yearsSet[d.Format("2006")] = struct{}{}
		monthsSet[d.Format("01")] = struct{}{}
		daysSet[d.Format("02")] = struct{}{}
		dateSet[d.Format("2006-01-02")] = struct{}{}
	}
	years := sortedKeys(yearsSet)
	months := sortedKeys(monthsSet)
	days := sortedKeys(daysSet)
	if len(years)*len(months)*len(days) != len(dateSet) {
		return nil, nil, nil, errors.New("legacy date ranges spanning multiple month/day combinations are not representable exactly in the modern CDS API; please use explicit year/month/day fields")
	}
	return years, months, days, nil
}

func expandDates(value any) ([]time.Time, error) {
	switch v := value.(type) {
	case string:
		return expandDateString(v)
	case []any:
		var out []time.Time
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("unsupported date item %T", item)
			}
			dates, err := expandDateString(s)
			if err != nil {
				return nil, err
			}
			out = append(out, dates...)
		}
		return uniqueDates(out), nil
	default:
		return nil, fmt.Errorf("unsupported date value %T", value)
	}
}

func expandDateString(value string) ([]time.Time, error) {
	parts := strings.Split(value, "/")
	switch len(parts) {
	case 1:
		t, err := time.Parse("2006-01-02", parts[0])
		if err != nil {
			return nil, fmt.Errorf("invalid date %q", value)
		}
		return []time.Time{t}, nil
	case 2:
		start, err := time.Parse("2006-01-02", parts[0])
		if err != nil {
			return nil, fmt.Errorf("invalid date %q", value)
		}
		end, err := time.Parse("2006-01-02", parts[1])
		if err != nil {
			return nil, fmt.Errorf("invalid date %q", value)
		}
		if end.Before(start) {
			return nil, fmt.Errorf("invalid date range %q", value)
		}
		var out []time.Time
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			out = append(out, d)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported date syntax %q", value)
	}
}

func uniqueDates(values []time.Time) []time.Time {
	seen := map[string]time.Time{}
	for _, value := range values {
		seen[value.Format("2006-01-02")] = value
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]time.Time, 0, len(keys))
	for _, key := range keys {
		out = append(out, seen[key])
	}
	return out
}

func sortedKeys(values map[string]struct{}) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func shouldWrapModernValue(key string, value any) bool {
	switch key {
	case "data_format", "download_format":
		return false
	}
	switch value.(type) {
	case string:
		return true
	default:
		return false
	}
}

func mapModernState(status string) string {
	switch status {
	case "successful":
		return "completed"
	case "accepted":
		return "queued"
	default:
		return status
	}
}

func findLink(links []modernLink, rel string) string {
	for _, link := range links {
		if link.Rel == rel {
			return link.Href
		}
	}
	return ""
}

func checkModernError(statusCode int, title, message, detail string) error {
	if statusCode >= 200 && statusCode < 300 {
		return nil
	}
	parts := []string{}
	for _, part := range []string{title, message, detail} {
		part = strings.TrimSpace(part)
		if part != "" && !containsString(parts, part) {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return fmt.Errorf("unexpected status: %d", statusCode)
	}
	return errors.New(strings.Join(parts, ": "))
}

func resolveURL(base, ref string) string {
	baseURL, err := url.Parse(base)
	if err != nil {
		return ref
	}
	refURL, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return baseURL.ResolveReference(refURL).String()
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func popTarget(targets *[]string) string {
	if targets == nil || len(*targets) == 0 {
		return ""
	}
	target := (*targets)[0]
	*targets = (*targets)[1:]
	return target
}
