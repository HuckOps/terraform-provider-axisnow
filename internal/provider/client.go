// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// defaultAPIBaseURL is the base URL of the AxisNow client API.
const defaultAPIBaseURL = "https://api.axisnow.io/client/v1"

// apiClient is a minimal HTTP client for the AxisNow client v1 API.
type apiClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// newAPIClient builds an API client for the given base URL and bearer token.
func newAPIClient(baseURL, token string) *apiClient {
	return &apiClient{
		baseURL: baseURL,
		token:   token,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

// apiError represents a single error entry in the AxisNow response envelope.
type apiError struct {
	Code    any    `json:"code"`
	Message string `json:"message"`
}

// apiEnvelope is the standard AxisNow response envelope. The result field is
// kept raw because its shape depends on the endpoint, and some error responses
// omit result or carry a placeholder object in it.
type apiEnvelope struct {
	Success    *bool           `json:"success"`
	Errors     []apiError      `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo *resultInfo     `json:"result_info"`
}

// bareError is the error structure returned outside the standard envelope,
// for example when a route does not exist.
type bareError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// resultInfo holds the pagination metadata returned with list results. Count
// is the number of matches across all pages, not the length of the current
// page.
type resultInfo struct {
	Page       int64 `json:"page"`
	PerPage    int64 `json:"per_page"`
	Count      int64 `json:"count"`
	TotalCount int64 `json:"total_count"`
}

// do performs an authenticated JSON request and returns the parsed response
// envelope. The API is served behind a CDN whose cache key does not include
// the Authorization header, so every request carries no-cache headers and a
// cache-busting query parameter.
func (c *apiClient) do(ctx context.Context, method, endpoint string, body any) (*apiEnvelope, error) {
	statusCode, data, err := c.doRaw(ctx, method, endpoint, body)

	if err != nil {
		return nil, err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("parsing response (HTTP %d): %w", statusCode, err)
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return nil, requestError(statusCode, data, &envelope)
	}

	return &envelope, nil
}

// doRaw performs an authenticated JSON request and returns the HTTP status
// code and raw response body. Callers that need to inspect specific business
// error codes use this instead of do.
func (c *apiClient) doRaw(ctx context.Context, method, endpoint string, body any) (int, []byte, error) {
	url := fmt.Sprintf("%s%s?_=%d", c.baseURL, endpoint, time.Now().UnixNano())

	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)

		if err != nil {
			return 0, nil, fmt.Errorf("marshaling request body: %w", err)
		}

		payload = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, payload)

	if err != nil {
		return 0, nil, fmt.Errorf("building request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")

	httpResp, err := c.http.Do(req)

	if err != nil {
		return 0, nil, fmt.Errorf("performing request: %w", err)
	}

	defer func() {
		_ = httpResp.Body.Close()
	}()

	data, err := io.ReadAll(httpResp.Body)

	if err != nil {
		return 0, nil, fmt.Errorf("reading response body: %w", err)
	}

	return httpResp.StatusCode, data, nil
}

// requestError builds an error from either the standard envelope or the bare
// error structure some endpoints return.
func requestError(statusCode int, raw []byte, envelope *apiEnvelope) error {
	if len(envelope.Errors) == 0 {
		var bare bareError

		if json.Unmarshal(raw, &bare) == nil && bare.Code != "" {
			return fmt.Errorf("AxisNow API error (HTTP %d, %s): %s", statusCode, bare.Code, bare.Message)
		}

		return fmt.Errorf("AxisNow API error: HTTP %d", statusCode)
	}

	first := envelope.Errors[0]
	message := first.Message

	if len(message) > 300 {
		message = message[:300] + "..."
	}

	return fmt.Errorf("AxisNow API error (HTTP %d, code %v): %s", statusCode, first.Code, message)
}

// subscriptionDomain is a domain bound to a subscription.
type subscriptionDomain struct {
	UUID                  string `json:"uuid"`
	ShareCode             string `json:"share_code"`
	TenantUUID            string `json:"tenant_uuid"`
	DNSDomainUUID         string `json:"dns_domain_uuid"`
	SharerTenantUUID      string `json:"sharer_tenant_uuid"`
	DNSProviderUUID       string `json:"dns_provider_uuid"`
	DNSProviderType       string `json:"dns_provider_type"`
	ShareSubscriptionUUID string `json:"share_subscription_uuid"`
	ExpireAt              string `json:"expire_at"`
	Status                string `json:"status"`
	CreatedAt             string `json:"created_at"`
	UpdatedAt             string `json:"updated_at"`
}

// subscriptionEntity is a tenant subscription as returned by the API. The
// quota and bandwidth limits are absent when their mode is not fixed, hence
// the pointer types. used_bytes is a JSON string encoding of an int64.
type subscriptionEntity struct {
	UUID                         string               `json:"uuid"`
	TenantUUID                   string               `json:"tenant_uuid"`
	Status                       string               `json:"status"`
	ShareCode                    string               `json:"share_code"`
	CreatedAt                    string               `json:"created_at"`
	UpdatedAt                    string               `json:"updated_at"`
	ExpireAt                     string               `json:"expire_at"`
	SubscriptionDomains          []subscriptionDomain `json:"subscription_domains"`
	SharerTenantUUID             string               `json:"sharer_tenant_uuid"`
	SubscriptionEIPsCount        int64                `json:"subscription_eips_count"`
	SubscriptionCnameCount       int64                `json:"subscription_cname_count"`
	SubscriptionPrivateEIPsCount int64                `json:"subscription_private_eips_count"`
	QuotaMode                    string               `json:"quota_mode"`
	EffectiveQuotaMode           string               `json:"effective_quota_mode"`
	EffectiveQuotaMB             *int64               `json:"effective_quota_mb"`
	UsedBytes                    string               `json:"used_bytes"`
	OverQuota                    bool                 `json:"over_quota"`
	UsageUpdatedAt               string               `json:"usage_updated_at"`
	Transitioning                bool                 `json:"transitioning"`
	QuotaPeriod                  string               `json:"quota_period"`
	PeakBandwidthMode            string               `json:"peak_bandwidth_mode"`
	EffectivePeakBandwidthMode   string               `json:"effective_peak_bandwidth_mode"`
	EffectivePeakBandwidthMbps   *int64               `json:"effective_peak_bandwidth_mbps"`
}

// createSubscriptionRequest is the body for POST /tenant_subscriptions.
type createSubscriptionRequest struct {
	ShareCode string `json:"share_code"`
}

// shareDomainItem is a domain entry returned in the create response.
type shareDomainItem struct {
	UUID            string `json:"uuid"`
	ShareCode       string `json:"share_code"`
	DNSDomainUUID   string `json:"dns_domain_uuid"`
	AllocationType  string `json:"allocation_type"`
	Status          string `json:"status"`
	SubscriberCount int64  `json:"subscriber_count"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

// createSubscriptionResult is the result of POST /tenant_subscriptions. It
// only contains a subset of the entity fields, so callers must read the full
// subscription afterwards.
type createSubscriptionResult struct {
	UUID         string            `json:"uuid"`
	ShareDomains []shareDomainItem `json:"share_domains"`
	CreatedAt    string            `json:"created_at"`
	UpdatedAt    string            `json:"updated_at"`
}

// updateSubscriptionStatusRequest is the body for
// PATCH /tenant_subscriptions/{uuid}. The API only accepts active or
// cancelled; cancelled subscriptions are removed by the server.
type updateSubscriptionStatusRequest struct {
	Status string `json:"status"`
}

// listSubscriptionsRequest is the body for POST /tenant_subscriptions/filter.
type listSubscriptionsRequest struct {
	Page    int64 `json:"page"`
	PerPage int64 `json:"per_page"`
}

// createSubscription subscribes the tenant to a share code.
func (c *apiClient) createSubscription(ctx context.Context, shareCode string) (*createSubscriptionResult, error) {
	envelope, err := c.do(ctx, http.MethodPost, "/tenant_subscriptions", createSubscriptionRequest{ShareCode: shareCode})

	if err != nil {
		return nil, err
	}

	var result createSubscriptionResult

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing create subscription result: %w", err)
	}

	return &result, nil
}

// updateSubscriptionStatus sets the subscription status.
func (c *apiClient) updateSubscriptionStatus(ctx context.Context, uuid, status string) error {
	_, err := c.do(ctx, http.MethodPatch, "/tenant_subscriptions/"+uuid, updateSubscriptionStatusRequest{Status: status})

	return err
}

// listSubscriptions returns one page of tenant subscriptions. The API exposes
// no single-subscription read endpoint, so lookups scan this list. The filter
// endpoint only accepts page and per_page here; the server supports further
// filter fields, but none that select by uuid.
func (c *apiClient) listSubscriptions(ctx context.Context, page, perPage int64) ([]subscriptionEntity, *resultInfo, error) {
	envelope, err := c.do(ctx, http.MethodPost, "/tenant_subscriptions/filter", listSubscriptionsRequest{Page: page, PerPage: perPage})

	if err != nil {
		return nil, nil, err
	}

	var subscriptions []subscriptionEntity

	if err := json.Unmarshal(envelope.Result, &subscriptions); err != nil {
		return nil, nil, fmt.Errorf("parsing subscription list: %w", err)
	}

	return subscriptions, envelope.ResultInfo, nil
}

// getSubscription scans the subscription list for the given uuid. It returns
// nil when the subscription does not exist.
func (c *apiClient) getSubscription(ctx context.Context, uuid string) (*subscriptionEntity, error) {
	const perPage = int64(500)

	for page := int64(1); ; page++ {
		subscriptions, info, err := c.listSubscriptions(ctx, page, perPage)

		if err != nil {
			return nil, err
		}

		for i := range subscriptions {
			if subscriptions[i].UUID == uuid {
				return &subscriptions[i], nil
			}
		}

		if int64(len(subscriptions)) < perPage || info == nil || (info.Count > 0 && page*perPage >= info.Count) {
			return nil, nil
		}
	}
}

// originObjectNotFoundCode is the business error code returned when an origin
// object does not exist.
const originObjectNotFoundCode = 403042

// originServer is a single origin server in a load balancing cluster.
type originServer struct {
	IP     string `json:"ip"`
	Weight int64  `json:"weight"`
}

// originAlgorithm is the load balancing algorithm object.
type originAlgorithm struct {
	Name string `json:"name"`
}

// originDNSResolver is the DNS resolver configuration. Servers is only
// meaningful for the customized mode.
type originDNSResolver struct {
	Mode    string   `json:"mode"`
	Servers []string `json:"servers,omitempty"`
}

// originPassiveCheck is the passive health check configuration returned by the
// API. It is absent when the passive check is disabled.
type originPassiveCheck struct {
	Enable   bool   `json:"enable"`
	Window   *int64 `json:"window,omitempty"`
	MaxFails *int64 `json:"max_fails,omitempty"`
}

// originActiveCheck is the active health check configuration returned by the
// API. It is absent when the active check is disabled.
type originActiveCheck struct {
	Enable   bool   `json:"enable"`
	Protocol string `json:"protocol"`
	Port     *int64 `json:"port,omitempty"`
	Timeout  *int64 `json:"timeout,omitempty"`
	Interval *int64 `json:"interval,omitempty"`
	Fall     *int64 `json:"fall,omitempty"`
	Rise     *int64 `json:"rise,omitempty"`
}

// originHealthCheck is the health check configuration. The API omits the whole
// object when neither the active nor the passive check is enabled.
type originHealthCheck struct {
	DownTime *int64              `json:"down_time,omitempty"`
	Passive  *originPassiveCheck `json:"passive,omitempty"`
	Active   *originActiveCheck  `json:"active,omitempty"`
}

// originObjectEntity is an origin object as returned by the API. Version is
// absent from filter results; ManagedBy and ExternalRef are absent when not
// set.
type originObjectEntity struct {
	UUID            string             `json:"uuid"`
	Name            string             `json:"name"`
	Description     string             `json:"description"`
	Version         *int64             `json:"version"`
	Algorithm       originAlgorithm    `json:"algorithm"`
	DNSResolver     *originDNSResolver `json:"dns_resolver"`
	PrimaryCluster  []originServer     `json:"primary_cluster"`
	BackupCluster   []originServer     `json:"backup_cluster"`
	HealthCheck     *originHealthCheck `json:"health_check"`
	ReferencedCount int64              `json:"referenced_count"`
	ManagedBy       *string            `json:"managed_by"`
	ExternalRef     *string            `json:"external_ref"`
	CreatedAt       string             `json:"created_at"`
	UpdatedAt       string             `json:"updated_at"`
}

// originObjectRequest is the body for creating and updating origin objects.
// Nil pointers are omitted from the JSON body, which the API treats as a reset
// to defaults for most fields. ManagedBy and ExternalRef are special: nil
// keeps the current value and a pointer to an empty string clears it.
type originObjectRequest struct {
	Name           string             `json:"name"`
	Description    *string            `json:"description,omitempty"`
	PrimaryCluster []originServer     `json:"primary_cluster"`
	BackupCluster  []originServer     `json:"backup_cluster,omitempty"`
	Algorithm      originAlgorithm    `json:"algorithm"`
	DNSResolver    *originDNSResolver `json:"dns_resolver,omitempty"`
	HealthCheck    *originHealthCheck `json:"health_check,omitempty"`
	ManagedBy      *string            `json:"managed_by,omitempty"`
	ExternalRef    *string            `json:"external_ref,omitempty"`
}

// createOriginObject creates an origin object.
func (c *apiClient) createOriginObject(ctx context.Context, request originObjectRequest) (*originObjectEntity, error) {
	envelope, err := c.do(ctx, http.MethodPost, "/endpoints/origin_objects", request)

	if err != nil {
		return nil, err
	}

	var result originObjectEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing create origin object result: %w", err)
	}

	return &result, nil
}

// getOriginObject reads a single origin object. It returns nil when the
// object does not exist.
func (c *apiClient) getOriginObject(ctx context.Context, uuid string) (*originObjectEntity, error) {
	statusCode, data, err := c.doRaw(ctx, http.MethodGet, "/endpoints/origin_objects/"+uuid, nil)

	if err != nil {
		return nil, err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("parsing origin object response (HTTP %d): %w", statusCode, err)
	}

	if len(envelope.Errors) > 0 {
		if code, ok := envelope.Errors[0].Code.(float64); ok && int64(code) == originObjectNotFoundCode {
			return nil, nil
		}
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return nil, requestError(statusCode, data, &envelope)
	}

	var result originObjectEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing origin object result: %w", err)
	}

	return &result, nil
}

// updateOriginObject replaces an origin object. The API applies full
// replacement semantics: omitted optional fields are reset to defaults.
func (c *apiClient) updateOriginObject(ctx context.Context, uuid string, request originObjectRequest) (*originObjectEntity, error) {
	envelope, err := c.do(ctx, http.MethodPut, "/endpoints/origin_objects/"+uuid, request)

	if err != nil {
		return nil, err
	}

	var result originObjectEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing update origin object result: %w", err)
	}

	return &result, nil
}

// deleteOriginObject removes an origin object. Deleting an object that no
// longer exists is treated as success.
func (c *apiClient) deleteOriginObject(ctx context.Context, uuid string) error {
	statusCode, data, err := c.doRaw(ctx, http.MethodDelete, "/endpoints/origin_objects/"+uuid, nil)

	if err != nil {
		return err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("parsing delete origin object response (HTTP %d): %w", statusCode, err)
	}

	if len(envelope.Errors) > 0 {
		if code, ok := envelope.Errors[0].Code.(float64); ok && int64(code) == originObjectNotFoundCode {
			return nil
		}
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return requestError(statusCode, data, &envelope)
	}

	return nil
}

// filterOriginObjects returns the origin objects matching the given uuids.
func (c *apiClient) filterOriginObjects(ctx context.Context, uuids []string) ([]originObjectEntity, error) {
	envelope, err := c.do(ctx, http.MethodPost, "/endpoints/origin_objects/filter", map[string][]string{"object_uuids": uuids})

	if err != nil {
		return nil, err
	}

	var result []originObjectEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing origin object filter result: %w", err)
	}

	return result, nil
}

// certificateNotFoundCode is the business error code returned when a
// certificate does not exist.
const certificateNotFoundCode = 600000

// certificateIssuer describes the issuer of a certificate. Only organization
// and common_name are always present.
type certificateIssuer struct {
	Country          *string `json:"country"`
	Organization     *string `json:"organization"`
	OrganizationUnit *string `json:"organization_unit"`
	CommonName       *string `json:"common_name"`
}

// certificateSubject describes the holder of a certificate. Only common_name
// is always present.
type certificateSubject struct {
	CommonName       *string `json:"common_name"`
	Organization     *string `json:"organization"`
	OrganizationUnit *string `json:"organization_unit"`
}

// dcvDelegation describes the DNS validation record the platform expects for
// a certificate domain. Absent until the platform created the record, and
// only present for application certificates validated over DNS.
type dcvDelegation struct {
	UUID        string `json:"uuid"`
	Domain      string `json:"domain"`
	CNAME       string `json:"cname"`
	CNAMETarget string `json:"cname_target"`
	Status      string `json:"status"`
	Zone        string `json:"zone"`
}

// certificateEntity is a certificate as returned by the API. Pending or
// failed application certificates carry empty issuer, subject and certificate
// content and zero validity timestamps. The renewal status is absent from
// create responses; issuer and subject fields beyond the required ones are
// absent when empty. ManagedBy and ExternalRef are absent when not set.
type certificateEntity struct {
	UUID            string              `json:"uuid"`
	Name            string              `json:"name"`
	Type            string              `json:"type"`
	SubjectNames    []string            `json:"subject_name"`
	Issuer          *certificateIssuer  `json:"issuer"`
	Subject         *certificateSubject `json:"subject"`
	IssueTime       *int64              `json:"issue_time"`
	ExpireTime      *int64              `json:"expire_time"`
	Certificate     string              `json:"certificate"`
	CertificateECC  string              `json:"certificate_ecc"`
	ReferencedCount int64               `json:"referenced_count"`
	OrderType       string              `json:"order_type"`
	OrderStatus     string              `json:"order_status"`
	DCVDelegation   *dcvDelegation      `json:"dcv_delegation"`
	RenewalStatus   *string             `json:"renewal_status"`
	ManagedBy       *string             `json:"managed_by"`
	ExternalRef     *string             `json:"external_ref"`
	CreatedAt       string              `json:"created_at"`
	UpdatedAt       string              `json:"updated_at"`
}

// createCertificateRequest is the body for POST /certificates. An upload
// carries Name, Certificate and PrivateKey; an application carries Domain and
// lets the server name the certificate after the domain.
type createCertificateRequest struct {
	Type        string  `json:"type"`
	Name        string  `json:"name,omitempty"`
	Certificate string  `json:"certificate,omitempty"`
	PrivateKey  string  `json:"private_key,omitempty"`
	Domain      string  `json:"domain,omitempty"`
	ManagedBy   *string `json:"managed_by,omitempty"`
	ExternalRef *string `json:"external_ref,omitempty"`
}

// updateCertificateRequest is the body for PUT /certificates/{uuid}. The API
// applies partial update semantics: omitted fields keep their current values.
// Certificate and PrivateKey are only sent when the content is replaced, and
// they must be sent together. Nil ManagedBy and ExternalRef keep their current
// values, pointers to an empty string clear them.
type updateCertificateRequest struct {
	Name        string  `json:"name"`
	Certificate *string `json:"certificate,omitempty"`
	PrivateKey  *string `json:"private_key,omitempty"`
	ManagedBy   *string `json:"managed_by,omitempty"`
	ExternalRef *string `json:"external_ref,omitempty"`
}

// certificateFilterCondition is a single filter condition of the certificates
// filter request.
type certificateFilterCondition struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Value    []string `json:"value"`
}

// certificateFilterGroup is a group of conditions combined with AND.
type certificateFilterGroup struct {
	And []certificateFilterCondition `json:"and"`
}

// certificateFilterOr is the filter object of the certificates filter request.
type certificateFilterOr struct {
	Or []certificateFilterGroup `json:"or"`
}

// filterCertificatesRequest is the body for POST /certificates/filter.
type filterCertificatesRequest struct {
	Page    int64               `json:"page"`
	PerPage int64               `json:"per_page"`
	Filter  certificateFilterOr `json:"filter"`
}

// createCertificate uploads a certificate. The API parses the PEM content and
// derives the subject, issuer and validity period from it.
func (c *apiClient) createCertificate(ctx context.Context, request createCertificateRequest) (*certificateEntity, error) {
	envelope, err := c.do(ctx, http.MethodPost, "/certificates", request)

	if err != nil {
		return nil, err
	}

	var result certificateEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing create certificate result: %w", err)
	}

	return &result, nil
}

// getCertificate reads a single certificate. It returns nil when the
// certificate does not exist.
func (c *apiClient) getCertificate(ctx context.Context, uuid string) (*certificateEntity, error) {
	statusCode, data, err := c.doRaw(ctx, http.MethodGet, "/certificates/"+uuid, nil)

	if err != nil {
		return nil, err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("parsing certificate response (HTTP %d): %w", statusCode, err)
	}

	if len(envelope.Errors) > 0 {
		if code, ok := envelope.Errors[0].Code.(float64); ok && int64(code) == certificateNotFoundCode {
			return nil, nil
		}
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return nil, requestError(statusCode, data, &envelope)
	}

	var result certificateEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing certificate result: %w", err)
	}

	return &result, nil
}

// updateCertificate applies a partial update to a certificate.
func (c *apiClient) updateCertificate(ctx context.Context, uuid string, request updateCertificateRequest) (*certificateEntity, error) {
	envelope, err := c.do(ctx, http.MethodPut, "/certificates/"+uuid, request)

	if err != nil {
		return nil, err
	}

	var result certificateEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing update certificate result: %w", err)
	}

	return &result, nil
}

// deleteCertificate removes a certificate. Deleting a certificate that no
// longer exists is treated as success.
func (c *apiClient) deleteCertificate(ctx context.Context, uuid string) error {
	statusCode, data, err := c.doRaw(ctx, http.MethodDelete, "/certificates/"+uuid, nil)

	if err != nil {
		return err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("parsing delete certificate response (HTTP %d): %w", statusCode, err)
	}

	if len(envelope.Errors) > 0 {
		if code, ok := envelope.Errors[0].Code.(float64); ok && int64(code) == certificateNotFoundCode {
			return nil
		}
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return requestError(statusCode, data, &envelope)
	}

	return nil
}

// filterCertificates returns one page of the certificates matching the given
// uuids.
func (c *apiClient) filterCertificates(ctx context.Context, uuids []string, page, perPage int64) ([]certificateEntity, *resultInfo, error) {
	conditions := make([]certificateFilterCondition, 0, len(uuids))

	if len(uuids) > 0 {
		conditions = append(conditions, certificateFilterCondition{
			Field:    "uuid",
			Operator: "in",
			Value:    uuids,
		})
	}

	request := filterCertificatesRequest{
		Page:    page,
		PerPage: perPage,
		Filter:  certificateFilterOr{Or: []certificateFilterGroup{{And: conditions}}},
	}

	envelope, err := c.do(ctx, http.MethodPost, "/certificates/filter", request)

	if err != nil {
		return nil, nil, err
	}

	var result []certificateEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, nil, fmt.Errorf("parsing certificate filter result: %w", err)
	}

	return result, envelope.ResultInfo, nil
}

// endpointNotFoundCode is the business error code returned when an endpoint
// does not exist.
const endpointNotFoundCode = 404019

// endpointOriginAddress is the origin (upstream) address of an endpoint. The
// platform resolves direct IP addresses into Origin Address Objects, so the
// API only ever answers with the object reference form.
type endpointOriginAddress struct {
	Type       string `json:"type"`
	ObjectUUID string `json:"object_uuid"`
}

// endpointOrigin describes an upstream target and how to forward to it.
type endpointOrigin struct {
	Address  endpointOriginAddress `json:"address"`
	Protocol *string               `json:"protocol,omitempty"`
	Host     *string               `json:"host,omitempty"`
	Port     *int64                `json:"port,omitempty"`
	Path     *string               `json:"path,omitempty"`
}

// endpointRoute is a path-based routing rule of an HTTP endpoint.
type endpointRoute struct {
	Path   string         `json:"path"`
	Ports  []string       `json:"ports,omitempty"`
	Origin endpointOrigin `json:"origin"`
}

// endpointProxyItem is a TCP proxy rule of a TCP endpoint.
type endpointProxyItem struct {
	TCPPorts []string       `json:"tcp_ports"`
	Origin   endpointOrigin `json:"origin"`
}

// endpointClientAddress is the address clients use to reach the endpoint. The
// verification fields only appear in responses and are index-aligned with
// Address.
type endpointClientAddress struct {
	Type              string   `json:"type"`
	Address           []string `json:"address"`
	VerifyStatuses    []string `json:"address_verify_statuses,omitempty"`
	VerificationUUIDs []string `json:"address_domain_verification_uuids,omitempty"`
}

// endpointListen carries the edge listen ports of an HTTP endpoint. Both
// fields are optional and default to HTTP 80 and HTTPS 443.
type endpointListen struct {
	HTTPPorts  []string `json:"http_ports,omitempty"`
	HTTPSPorts []string `json:"https_ports,omitempty"`
}

// endpointConf is the endpoint configuration. HTTP endpoints carry either
// Origin or Routes, TCP endpoints carry Proxy.
type endpointConf struct {
	ClientAddress endpointClientAddress `json:"client_address"`
	Listen        *endpointListen       `json:"listen,omitempty"`
	Origin        *endpointOrigin       `json:"origin,omitempty"`
	Routes        []endpointRoute       `json:"routes,omitempty"`
	Proxy         []endpointProxyItem   `json:"proxy,omitempty"`
}

// endpointCert is the certificate status block of an HTTP endpoint.
type endpointCert struct {
	Status string `json:"status"`
}

// endpointEntity is an endpoint as returned by the API. Version is absent
// from filter results; ManagedBy and ExternalRef are absent when not set.
type endpointEntity struct {
	UUID            string        `json:"uuid"`
	Name            string        `json:"name"`
	Description     string        `json:"description"`
	Type            string        `json:"type"`
	Version         *int64        `json:"version"`
	Conf            *endpointConf `json:"conf"`
	Disable         bool          `json:"disable"`
	ReferencedCount int64         `json:"referenced_count"`
	Cert            *endpointCert `json:"cert"`
	ManagedBy       *string       `json:"managed_by"`
	ExternalRef     *string       `json:"external_ref"`
	CreatedAt       string        `json:"created_at"`
	UpdatedAt       string        `json:"updated_at"`
}

// endpointCreateRequest is the body for POST /endpoints/entities and
// PUT /endpoints/entities/{uuid}. Omitted Description, ManagedBy and
// ExternalRef keep their current values on update, and a pointer to an empty
// string clears them.
type endpointCreateRequest struct {
	Type        string       `json:"type"`
	Name        *string      `json:"name,omitempty"`
	Description *string      `json:"description,omitempty"`
	Conf        endpointConf `json:"conf"`
	ManagedBy   *string      `json:"managed_by,omitempty"`
	ExternalRef *string      `json:"external_ref,omitempty"`
}

// endpointPatchRequest is the body for PATCH /endpoints/entities/{uuid},
// which toggles the endpoint status.
type endpointPatchRequest struct {
	Disable bool `json:"disable"`
}

// endpointFilterCondition is a single filter condition of the endpoints
// filter request.
type endpointFilterCondition struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Value    []string `json:"value"`
}

// endpointFilterGroup is a group of conditions combined with AND.
type endpointFilterGroup struct {
	And []endpointFilterCondition `json:"and"`
}

// endpointFilterOr is the filter object of the endpoints filter request.
type endpointFilterOr struct {
	Or []endpointFilterGroup `json:"or"`
}

// endpointFilterRequest is the body for POST /endpoints/entities/filter.
type endpointFilterRequest struct {
	Page    int64            `json:"page"`
	PerPage int64            `json:"per_page"`
	Filter  endpointFilterOr `json:"filter"`
}

// createEndpoint creates an endpoint.
func (c *apiClient) createEndpoint(ctx context.Context, request endpointCreateRequest) (*endpointEntity, error) {
	envelope, err := c.do(ctx, http.MethodPost, "/endpoints/entities", request)

	if err != nil {
		return nil, err
	}

	var result endpointEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing create endpoint result: %w", err)
	}

	return &result, nil
}

// getEndpoint reads a single endpoint. It returns nil when the endpoint does
// not exist.
func (c *apiClient) getEndpoint(ctx context.Context, uuid string) (*endpointEntity, error) {
	statusCode, data, err := c.doRaw(ctx, http.MethodGet, "/endpoints/entities/"+uuid, nil)

	if err != nil {
		return nil, err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("parsing endpoint response (HTTP %d): %w", statusCode, err)
	}

	if len(envelope.Errors) > 0 {
		if code, ok := envelope.Errors[0].Code.(float64); ok && int64(code) == endpointNotFoundCode {
			return nil, nil
		}
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return nil, requestError(statusCode, data, &envelope)
	}

	var result endpointEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing endpoint result: %w", err)
	}

	return &result, nil
}

// updateEndpoint replaces the endpoint configuration.
func (c *apiClient) updateEndpoint(ctx context.Context, uuid string, request endpointCreateRequest) (*endpointEntity, error) {
	envelope, err := c.do(ctx, http.MethodPut, "/endpoints/entities/"+uuid, request)

	if err != nil {
		return nil, err
	}

	var result endpointEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing update endpoint result: %w", err)
	}

	return &result, nil
}

// patchEndpointStatus toggles the enabled status of an endpoint.
func (c *apiClient) patchEndpointStatus(ctx context.Context, uuid string, disable bool) (*endpointEntity, error) {
	envelope, err := c.do(ctx, http.MethodPatch, "/endpoints/entities/"+uuid, endpointPatchRequest{Disable: disable})

	if err != nil {
		return nil, err
	}

	var result endpointEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, fmt.Errorf("parsing patch endpoint result: %w", err)
	}

	return &result, nil
}

// deleteEndpoint removes an endpoint. Deleting an endpoint that no longer
// exists is treated as success.
func (c *apiClient) deleteEndpoint(ctx context.Context, uuid string) error {
	statusCode, data, err := c.doRaw(ctx, http.MethodDelete, "/endpoints/entities/"+uuid, nil)

	if err != nil {
		return err
	}

	var envelope apiEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("parsing delete endpoint response (HTTP %d): %w", statusCode, err)
	}

	if len(envelope.Errors) > 0 {
		if code, ok := envelope.Errors[0].Code.(float64); ok && int64(code) == endpointNotFoundCode {
			return nil
		}
	}

	if statusCode < 200 || statusCode >= 300 || (envelope.Success != nil && !*envelope.Success) {
		return requestError(statusCode, data, &envelope)
	}

	return nil
}

// filterEndpoints returns one page of the endpoints matching the given uuids.
func (c *apiClient) filterEndpoints(ctx context.Context, uuids []string, page, perPage int64) ([]endpointEntity, *resultInfo, error) {
	conditions := make([]endpointFilterCondition, 0, len(uuids))

	if len(uuids) > 0 {
		conditions = append(conditions, endpointFilterCondition{
			Field:    "uuid",
			Operator: "in",
			Value:    uuids,
		})
	}

	envelope, err := c.do(ctx, http.MethodPost, "/endpoints/entities/filter", endpointFilterRequest{
		Page:    page,
		PerPage: perPage,
		Filter:  endpointFilterOr{Or: []endpointFilterGroup{{And: conditions}}},
	})

	if err != nil {
		return nil, nil, err
	}

	var result []endpointEntity

	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		return nil, nil, fmt.Errorf("parsing endpoint filter result: %w", err)
	}

	return result, envelope.ResultInfo, nil
}
