package ztgateway

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/zscaler/zscaler-sdk-go/v3/zscaler"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/errorx"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/activation"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/locationmanagement/locationtemplate"
)

const (
	ztGatewayEndpoint = "/ztw/api/v1/ztGateway"
)

type ZtGateway struct {
	ID                       int         `json:"id,omitempty"`
	Name                     string      `json:"name,omitempty"`
	Platform                 string      `json:"platform,omitempty"`
	Region                   string      `json:"region,omitempty"`
	AvailabilityZoneIDs      []string    `json:"availabilityZoneIds,omitempty"`
	DrTestingMode            bool        `json:"drTestingMode"`
	HealthStatus             string      `json:"healthStatus,omitempty"`
	EndpointServiceName      string      `json:"endpointServiceName,omitempty"`
	InterceptDeploymentGroup string      `json:"producerIdg,omitempty"`
	ProvData                 *ZtProvData `json:"provData,omitempty"`
}

type ZtProvData struct {
	LocationName          string              `json:"locationName,omitempty"`
	LocationTemplate      *ZtLocationTemplate `json:"locationTemplate,omitempty"`
	AllowedAccounts       []string            `json:"allowedAccounts,omitempty"`
	AdditionalAwsAccounts []string            `json:"additionalAwsAccounts,omitempty"`
	AccountGroups         []string            `json:"accountGroups,omitempty"`
	DrTestingMode         bool                `json:"drTestingMode"`
}

type ZtLocationTemplate struct {
	ID int `json:"id,omitempty"`
}

// Get fetches a ZTGW by its integer ID
func Get(ctx context.Context, service *zscaler.Service, id int) (*ZtGateway, *http.Response, error) {
	var gw ZtGateway
	err := service.Client.ReadResource(ctx, fmt.Sprintf("%s/%d", ztGatewayEndpoint, id), &gw)
	if err != nil {
		return nil, nil, err
	}
	return &gw, nil, nil
}

// List returns all gateways, optionally filtered by platform (AWS or GCP)
func List(ctx context.Context, service *zscaler.Service, platform string) ([]ZtGateway, error) {
	endpoint := ztGatewayEndpoint
	if platform != "" {
		endpoint = fmt.Sprintf("%s?platform=%s", ztGatewayEndpoint, strings.ToUpper(platform))
	}
	var gateways []ZtGateway
	err := service.Client.ReadResource(ctx, endpoint, &gateways)
	if err != nil {
		return nil, err
	}
	return gateways, nil
}

// GetByName searches for a gateway by name (and optional platform)
func GetByName(ctx context.Context, service *zscaler.Service, name string, platform string) (*ZtGateway, error) {
	gateways, err := List(ctx, service, platform)
	if err != nil {
		return nil, err
	}
	for _, gw := range gateways {
		if strings.EqualFold(gw.Name, name) {
			return &gw, nil
		}
	}
	return nil, fmt.Errorf("no zero trust gateway found with name: %s", name)
}

// Create provisions a new Zero Trust Gateway via OneAPI
func Create(ctx context.Context, service *zscaler.Service, gw *ZtGateway) (*ZtGateway, *http.Response, error) {
	// If location template is not specified, auto-discover the tenant's default
	if gw.ProvData != nil && (gw.ProvData.LocationTemplate == nil || gw.ProvData.LocationTemplate.ID == 0) {
		templates, err := locationtemplate.GetAll(ctx, service)
		if err == nil && len(templates) > 0 {
			gw.ProvData.LocationTemplate = &ZtLocationTemplate{ID: templates[0].ID}
			log.Printf("[DEBUG] Auto-associated default Location Template ID: %d", templates[0].ID)
		}
	}

	resp, err := service.Client.CreateResource(ctx, ztGatewayEndpoint, *gw)
	if err != nil {
		return nil, nil, err
	}

	created, ok := resp.(*ZtGateway)
	if !ok {
		return nil, nil, errors.New("object returned from api was not a ZtGateway pointer")
	}

	return created, nil, nil
}

// Delete removes a Zero Trust Gateway by ID
func Delete(ctx context.Context, service *zscaler.Service, id int) (*http.Response, error) {
	err := service.Client.DeleteResource(ctx, fmt.Sprintf("%s/%d", ztGatewayEndpoint, id))
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// ForceActivate activates pending changes in the Zscaler tenant
func ForceActivate(ctx context.Context, service *zscaler.Service) error {
	_, err := activation.ForceActivationStatus(ctx, service, activation.ECAdminActivation{})
	return err
}

// WaitForHealthy polls the gateway until healthStatus reaches HEALTHY (or timeout)
func WaitForHealthy(ctx context.Context, service *zscaler.Service, id int, timeout time.Duration) (*ZtGateway, error) {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	log.Printf("[INFO] Polling ZTGW %d until HEALTHY (timeout: %v)...", id, timeout)

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("timeout waiting for ZTGW %d to become HEALTHY after %v", id, timeout)
			}

			gw, _, err := Get(ctx, service, id)
			if err != nil {
				log.Printf("[WARN] Error reading ZTGW %d health: %v, retrying...", id, err)
				continue
			}

			health := strings.ToUpper(gw.HealthStatus)
			log.Printf("[INFO] ZTGW %d current health: %s", id, health)

			if health == "HEALTHY" {
				return gw, nil
			}
			if health == "FAILED" || health == "ERROR" {
				return nil, fmt.Errorf("ZTGW %d provisioning entered terminal error status: %s", id, health)
			}
		}
	}
}

// WaitForDeleted polls until the gateway returns 404 (confirmed deprovisioned)
func WaitForDeleted(ctx context.Context, service *zscaler.Service, id int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if time.Now().After(deadline) {
				return nil // Proceed even if poll times out
			}

			_, _, err := Get(ctx, service, id)
			if err != nil {
				if respErr, ok := err.(*errorx.ErrorResponse); ok && respErr.IsObjectNotFound() {
					log.Printf("[INFO] ZTGW %d confirmed deleted (404)", id)
					return nil
				}
				// Any 404 error string fallback
				if strings.Contains(err.Error(), "404") || strings.Contains(strings.ToLower(err.Error()), "not found") {
					log.Printf("[INFO] ZTGW %d confirmed deleted (404)", id)
					return nil
				}
			}
		}
	}
}
