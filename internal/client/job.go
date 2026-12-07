package client

import (
	"context"
	"net/url"
	"strconv"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// ListJobs lists the job runs of a metalake. A nil opts sends no query
// parameter, which is exactly the call servers before Gravitino 2.0.0 accept;
// otherwise the filter and sort parameters are serialised with the names
// jobs.yaml defines.
func (c *Client) ListJobs(ctx context.Context, metalake string, opts *models.JobListOptions) (*models.JobListResponse, error) {
	var result models.JobListResponse
	err := c.Get(ctx, jobRunsPath(metalake)+jobListQuery(opts), &result)
	return &result, err
}

// GetJob reads a single job run. A nil output sends no query parameter at all,
// so a read that does not want the captured logs never asks the server to fetch
// them.
func (c *Client) GetJob(ctx context.Context, metalake, jobID string, output *models.JobOutputOptions) (*models.JobResponse, error) {
	var result models.JobResponse
	err := c.Get(ctx, jobRunPath(metalake, jobID)+jobOutputQuery(output), &result)
	return &result, err
}

// jobListQuery serialises models.JobListOptions as the query string of
// GET /metalakes/{metalake}/jobs/runs. The parameter names are the ones
// jobs.yaml v2.0.0 declares (jobTemplateName, queuedAfter, startedAfter,
// finishedAfter, sortBy, sortOrder); unset fields are omitted so the server
// applies its own default.
func jobListQuery(opts *models.JobListOptions) string {
	if opts == nil {
		return ""
	}

	values := url.Values{}
	if opts.JobTemplateName != "" {
		values.Set("jobTemplateName", opts.JobTemplateName)
	}
	if opts.QueuedAfter != "" {
		values.Set("queuedAfter", opts.QueuedAfter)
	}
	if opts.StartedAfter != "" {
		values.Set("startedAfter", opts.StartedAfter)
	}
	if opts.FinishedAfter != "" {
		values.Set("finishedAfter", opts.FinishedAfter)
	}
	if opts.SortBy != "" {
		values.Set("sortBy", opts.SortBy)
	}
	if opts.SortOrder != "" {
		values.Set("sortOrder", opts.SortOrder)
	}

	return encodeQuery(values)
}

// jobOutputQuery serialises models.JobOutputOptions as the query string of
// GET /metalakes/{metalake}/jobs/runs/{jobId}. includeOutput=true is the opt-in
// jobs.yaml documents; without it the server returns null stdout/stderr and
// never fetches the output, so no parameter is sent for a nil options value.
func jobOutputQuery(output *models.JobOutputOptions) string {
	if output == nil {
		return ""
	}

	values := url.Values{"includeOutput": []string{"true"}}
	if output.MaxLines > 0 {
		values.Set("outputMaxLines", strconv.FormatInt(output.MaxLines, 10))
	}
	if output.MaxBytes > 0 {
		values.Set("outputMaxBytes", strconv.FormatInt(output.MaxBytes, 10))
	}

	return encodeQuery(values)
}

// encodeQuery renders values as a query string, including the leading "?". An
// empty set renders as the empty string so a caller can append it
// unconditionally.
func encodeQuery(values url.Values) string {
	if len(values) == 0 {
		return ""
	}
	return "?" + values.Encode()
}

// RunJob starts a job run for the given template. The server assigns the jobId.
func (c *Client) RunJob(ctx context.Context, metalake string, req *models.JobRunRequest) (*models.JobResponse, error) {
	var result models.JobResponse
	err := c.Post(ctx, jobRunsPath(metalake), req, &result)
	return &result, err
}

// CancelJob cancels a queued or running job. Gravitino offers no way to delete a
// job record; cancelling is the only terminal operation.
func (c *Client) CancelJob(ctx context.Context, metalake, jobID string) (*models.JobResponse, error) {
	var result models.JobResponse
	err := c.Post(ctx, jobRunPath(metalake, jobID), nil, &result)
	return &result, err
}

func (c *Client) ListJobTemplates(ctx context.Context, metalake string) (*models.JobTemplateListResponse, error) {
	var result models.JobTemplateListResponse
	err := c.Get(ctx, jobTemplatesPath(metalake)+"?details=true", &result)
	return &result, err
}

// RegisterJobTemplate registers a template. The API answers with a bare
// BaseResponse, so the caller has to read the template back to learn its audit
// information.
func (c *Client) RegisterJobTemplate(ctx context.Context, metalake string, req *models.JobTemplateRegisterRequest) (*models.BaseResponse, error) {
	var result models.BaseResponse
	err := c.Post(ctx, jobTemplatesPath(metalake), req, &result)
	return &result, err
}

func (c *Client) GetJobTemplate(ctx context.Context, metalake, name string) (*models.JobTemplateResponse, error) {
	var result models.JobTemplateResponse
	err := c.Get(ctx, jobTemplatePath(metalake, name), &result)
	return &result, err
}

func (c *Client) UpdateJobTemplate(ctx context.Context, metalake, name string, updates []interface{}) (*models.JobTemplateResponse, error) {
	var result models.JobTemplateResponse
	path := jobTemplatePath(metalake, name)
	err := c.Put(ctx, path, &models.JobTemplateUpdateRequest{Updates: updates}, &result)
	return &result, err
}

func (c *Client) DeleteJobTemplate(ctx context.Context, metalake, name string) (*models.DropResponse, error) {
	var result models.DropResponse
	path := jobTemplatePath(metalake, name)
	err := c.Delete(ctx, path, &result)
	return &result, err
}
