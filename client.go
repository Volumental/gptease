package gptease

import (
	"fmt"
	"os"
	"sync"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

var (
	defaultClient        openai.Client
	defaultClientInitErr error // Store the initialization error
	defaultClientOnce    sync.Once
)

// SetDefaultClient sets the default OpenAI API client.
//
// You usually don't need to call this function.
func SetDefaultClient(client openai.Client) {
	defaultClientOnce.Do(func() {
		defaultClient = client
	})
	defaultClient = client
}

// DefaultClient returns the default OpenAI API client. It will use the
// OPENAI_API_KEY environment variable to get your API key.
func DefaultClient() (openai.Client, error) {
	defaultClientOnce.Do(func() {
		apikey := os.Getenv("OPENAI_API_KEY")
		if apikey == "" {
			defaultClientInitErr = fmt.Errorf("OPENAI_API_KEY environment variable not set")
			return
		}
		defaultClient = openai.NewClient(option.WithAPIKey(apikey))
	})
	return defaultClient, defaultClientInitErr
}
