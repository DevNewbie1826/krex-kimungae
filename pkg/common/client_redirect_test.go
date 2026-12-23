package common

import (
	"errors"
	"net/http"
	"testing"
)

func TestNewClient_DefaultRedirectPolicy(t *testing.T) {
	if http.DefaultClient.CheckRedirect != nil {
		t.Fatal("precondition: http.DefaultClient.CheckRedirect != nil, want nil")
	}

	c := NewClient("https://api.test", "", "", "", nil, nil)
	if c.HttpClient == nil {
		t.Fatal("NewClient returned nil HttpClient")
	}
	if c.HttpClient.CheckRedirect == nil {
		t.Fatal("default HttpClient.CheckRedirect is nil; redirects would be followed")
	}

	err := c.HttpClient.CheckRedirect(&http.Request{}, nil)
	if !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect() = %v, want http.ErrUseLastResponse", err)
	}

	if http.DefaultClient.CheckRedirect != nil {
		t.Fatal("NewClient mutated http.DefaultClient.CheckRedirect")
	}
}

func TestNewClient_CallerHTTPClientPreserved(t *testing.T) {
	sentinel := errors.New("caller redirect policy")
	customRedirect := func(*http.Request, []*http.Request) error {
		return sentinel
	}

	t.Run("option-supplied client", func(t *testing.T) {
		custom := &http.Client{CheckRedirect: customRedirect}
		c := NewClient("https://api.test", "", "", "", nil, nil, func(bc *BaseClient) {
			bc.HttpClient = custom
		})

		if c.HttpClient != custom {
			t.Fatal("option-supplied HttpClient was replaced")
		}
		if err := c.HttpClient.CheckRedirect(&http.Request{}, nil); !errors.Is(err, sentinel) {
			t.Fatalf("CheckRedirect() = %v, want %v", err, sentinel)
		}
	})

	t.Run("directly assigned client", func(t *testing.T) {
		custom := &http.Client{CheckRedirect: customRedirect}
		c := NewClient("https://api.test", "", "", "", nil, nil)
		c.HttpClient = custom

		if c.HttpClient != custom {
			t.Fatal("directly assigned HttpClient was replaced")
		}
		if err := c.HttpClient.CheckRedirect(&http.Request{}, nil); !errors.Is(err, sentinel) {
			t.Fatalf("CheckRedirect() = %v, want %v", err, sentinel)
		}
	})

	t.Run("caller nil redirect policy stays nil", func(t *testing.T) {
		custom := &http.Client{}
		c := NewClient("https://api.test", "", "", "", nil, nil, func(bc *BaseClient) {
			bc.HttpClient = custom
		})

		if c.HttpClient != custom {
			t.Fatal("option-supplied HttpClient was replaced")
		}
		if c.HttpClient.CheckRedirect != nil {
			t.Fatal("caller HttpClient.CheckRedirect != nil, want nil")
		}
	})
}
