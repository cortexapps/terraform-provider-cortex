package cortex

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/dghubble/sling"
)

type SecretsClientInterface interface {
	Get(ctx context.Context, tagOrId string) (Secret, error)
	Create(ctx context.Context, req CreateSecretRequest) (Secret, error)
	Update(ctx context.Context, tagOrId string, req UpdateSecretRequest) (Secret, error)
	Delete(ctx context.Context, tagOrId string) error
}

type SecretsClient struct {
	client *HttpClient
}

var _ SecretsClientInterface = &SecretsClient{}

func (c *SecretsClient) Client() *sling.Sling {
	return c.client.Client()
}

/***********************************************************************************************************************
 * Types
 **********************************************************************************************************************/

// Secret is the API response for a secret. The API never returns the secret value.
type Secret struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Tag  string `json:"tag"`
}

// CreateSecretRequest is the POST body for creating a secret.
type CreateSecretRequest struct {
	Name   string `json:"name"`
	Secret string `json:"secret"`
	Tag    string `json:"tag"`
}

// UpdateSecretRequest is the PUT body. An omitted name clears the name, so send the name on every PUT. An omitted
// secret keeps the value. Secret is a pointer so that an empty value, which clears the secret, is still sent.
type UpdateSecretRequest struct {
	Name   string  `json:"name,omitempty"`
	Secret *string `json:"secret,omitempty"`
}

func secretRoute(tagOrId string) string {
	return Route("secrets", url.PathEscape(tagOrId))
}

/***********************************************************************************************************************
 * GET /api/v1/secrets/:tagOrId
 **********************************************************************************************************************/

func (c *SecretsClient) Get(ctx context.Context, tagOrId string) (Secret, error) {
	data := Secret{}
	apiError := ApiError{}

	response, err := c.Client().Get(secretRoute(tagOrId)).Receive(&data, &apiError)
	if err != nil {
		return data, errors.New("could not get secret: " + err.Error())
	}

	err = c.client.handleResponseStatus(response, &apiError)
	if err != nil {
		return data, err
	}

	return data, nil
}

/***********************************************************************************************************************
 * POST /api/v1/secrets
 **********************************************************************************************************************/

func (c *SecretsClient) Create(ctx context.Context, req CreateSecretRequest) (Secret, error) {
	data := Secret{}
	apiError := ApiError{}

	response, err := c.Client().Post(strings.TrimSuffix(Route("secrets", ""), "/")).BodyJSON(&req).Receive(&data, &apiError)
	if err != nil {
		return data, errors.New("could not create secret: " + err.Error())
	}

	err = c.client.handleResponseStatus(response, &apiError)
	if err != nil {
		return data, err
	}

	return data, nil
}

/***********************************************************************************************************************
 * PUT /api/v1/secrets/:tagOrId
 **********************************************************************************************************************/

func (c *SecretsClient) Update(ctx context.Context, tagOrId string, req UpdateSecretRequest) (Secret, error) {
	data := Secret{}
	apiError := ApiError{}

	response, err := c.Client().Put(secretRoute(tagOrId)).BodyJSON(&req).Receive(&data, &apiError)
	if err != nil {
		return data, errors.New("could not update secret: " + err.Error())
	}

	err = c.client.handleResponseStatus(response, &apiError)
	if err != nil {
		return data, err
	}

	return data, nil
}

/***********************************************************************************************************************
 * DELETE /api/v1/secrets/:tagOrId
 **********************************************************************************************************************/

func (c *SecretsClient) Delete(ctx context.Context, tagOrId string) error {
	apiError := ApiError{}

	// The API answers 200 with no body, so only the error body is decoded.
	response, err := c.Client().Delete(secretRoute(tagOrId)).Receive(nil, &apiError)
	if err != nil {
		return errors.New("could not delete secret: " + err.Error())
	}

	return c.client.handleResponseStatus(response, &apiError)
}
