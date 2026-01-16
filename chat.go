package gptease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/shared"
)

const DEFAULT_CHAT_MODEL = openai.ChatModelGPT5_2

var (
	ErrContentFilter      = errors.New("response omitted due to content filter")
	ErrNotFinished        = errors.New("response generation not finished")
	ErrTokenLimit         = errors.New("token limit reached")
	ErrUnexpectedResponse = errors.New("unexpected response from OpenAI API")
)

// Message wraps the OpenAI message type to allow adding methods.
type Message struct {
	openai.ChatCompletionMessageParamUnion
}

// Message role constants
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleSystem    = "system"
	RoleTool      = "tool"
	RoleDeveloper = "developer"
)

// Role returns the role of a message as a string.
// This works for both programmatically created messages and deserialized ones.
func (m Message) Role() string {
	if m.OfUser != nil {
		return RoleUser
	}
	if m.OfAssistant != nil {
		return RoleAssistant
	}
	if m.OfSystem != nil {
		return RoleSystem
	}
	if m.OfTool != nil {
		return RoleTool
	}
	if m.OfDeveloper != nil {
		return RoleDeveloper
	}
	if r := m.GetRole(); r != nil && *r != "" {
		return *r
	}
	return ""
}

type Dialogue []Message

func (d Dialogue) toParams() []openai.ChatCompletionMessageParamUnion {
	params := make([]openai.ChatCompletionMessageParamUnion, len(d))
	for i, m := range d {
		params[i] = m.ChatCompletionMessageParamUnion
	}
	return params
}

// ChatTweaks contains parameters that can be changed to alter the behavior of
// the AI, such as how random the responses should be. If parameters are not
// set, default values will be used by the API.
type ChatTweaks struct {
	// Temperature sets the corresponding parameter in the API call to OpenAI,
	// documented as follows:
	//
	// What sampling temperature to use, between 0 and 2. Higher values like
	// 0.8 will make the output more random, while lower values like 0.2 will
	// make it more focused and deterministic.
	//
	// We generally recommend altering this or top_p but not both.
	Temperature float64

	// TopP sets the corresponding parameter in the API call to OpenAI,
	// documented as follows:
	//
	// An alternative to sampling with temperature, called nucleus sampling,
	// where the model considers the results of the tokens with top_p
	// probability mass. So 0.1 means only the tokens comprising the top 10%
	// probability mass are considered.
	//
	// We generally recommend altering this or temperature but not both.
	TopP float64
}

// Chat is a wrapper around the OpenAI API that makes it easier to have a
// conversation with an AI. It keeps track of the dialogue and the parameters
// to use for the API calls.
type Chat struct {
	// Dialogue contains the messages exchanged between the user and the AI
	// thus far. It can be modified directly, but often it's more convenient
	// to use methods like UserSaid and AssistantSaid. The Dialogue will be
	// automatically updated when calling functions like Exchange or Talk.
	Dialogue Dialogue

	// Model is the name of the model to use for the chat. If empty, the
	// DEFAULT_MODEL will be used.
	Model string

	// Effort is the effort level to use for the chat. If empty, the
	// default effort level will be used.
	Effort string

	// Tweaks contains the parameters to use for the chat. If empty, the
	// default parameters will be used.
	Tweaks ChatTweaks

	// Tools contains the definitions of any functions that the AI may make
	// callbacks to. These can easily be created directly from Go functions
	// using the MakeTool function.
	Tools []Tool

	// InvocationHook is a function that is called when the AI is invoked.
	InvocationHook func(c *Chat)

	c *openai.Client
}

func (c *Chat) client() (client openai.Client, err error) {
	if c.c != nil {
		return *c.c, nil
	}
	return DefaultClient()
}

func (c *Chat) model() openai.ChatModel {
	if c.Model != "" {
		return openai.ChatModel(c.Model)
	}
	return DEFAULT_CHAT_MODEL
}

func (c *Chat) TalkWithFormat(name string, description string, response any) error {
	var responseType = reflect.TypeOf(response)
	if responseType.Kind() == reflect.Ptr {
		responseType = responseType.Elem()
	}
	var spec = readSpec(responseType)
	var b, err = json.MarshalIndent(spec, "", "  ")
	if err != nil {
		panic(err)
	}
	var format = openai.ChatCompletionNewParamsResponseFormatUnion{
		OfJSONSchema: &openai.ResponseFormatJSONSchemaParam{
			JSONSchema: openai.ResponseFormatJSONSchemaJSONSchemaParam{
				Name:        name,
				Description: openai.String(description),
				Schema:      json.RawMessage(b),
				Strict:      openai.Bool(true),
			},
		},
	}
	resp, err := c.talk(&format)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(resp), response)
}

// Talk asks the AI to generate a response to the dialogue so far. It returns
// the response or an error. The response is automatically added to the
// dialogue.
//
// If the chat has tools available for the AI to invoke, Talk will handle such
// invocations automatically, making multiple API calls as needed.
func (c *Chat) Talk() (response string, err error) {
	return c.talk(nil)
}

func (c *Chat) talk(format *openai.ChatCompletionNewParamsResponseFormatUnion) (response string, err error) {
	var tools []openai.ChatCompletionToolUnionParam
	for _, t := range c.Tools {
		tools = append(tools, t.openaiTool())
	}
	for {
		if c.InvocationHook != nil {
			c.InvocationHook(c)
		}
		client, err := c.client()
		if err != nil {
			return "", err
		}

		params := openai.ChatCompletionNewParams{
			Model:    c.model(),
			Messages: c.Dialogue.toParams(),
		}

		if c.Tweaks.Temperature != 0 {
			params.Temperature = openai.Float(c.Tweaks.Temperature)
		}
		if c.Tweaks.TopP != 0 {
			params.TopP = openai.Float(c.Tweaks.TopP)
		}
		if len(tools) > 0 {
			params.Tools = tools
		}
		if format != nil {
			params.ResponseFormat = *format
		}
		if c.Effort != "" {
			params.ReasoningEffort = shared.ReasoningEffort(c.Effort)
		}

		resp, err := client.Chat.Completions.New(context.Background(), params)
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("%w: OpenAI API returned no choices", ErrUnexpectedResponse)
		}

		choice := resp.Choices[0]
		switch choice.FinishReason {
		case "tool_calls":
			var calls = choice.Message.ToolCalls
			if len(calls) == 0 {
				return "", fmt.Errorf("%w: no calls provided", ErrUnexpectedResponse)
			}
			c.Dialogue = append(c.Dialogue, Message{choice.Message.ToParam()})
			for _, call := range calls {
				var toolErr error
				var out string
				if call.Type != "function" {
					toolErr = fmt.Errorf("error: unknown tool call type %s", call.Type)
				} else {
					var found bool
					for _, t := range c.Tools {
						if t.Name == call.Function.Name {
							out, toolErr = t.Handler(call.Function.Arguments)
							found = true
							break
						}
					}
					if !found {
						toolErr = fmt.Errorf("error: no tool found with name %s", call.Function.Name)
					}
				}
				var content string
				switch {
				case toolErr != nil:
					content = toolErr.Error()
				default:
					content = out
				}
				c.Dialogue = append(c.Dialogue, Message{openai.ToolMessage(content, call.ID)})
			}
			// Invoke the AI once again, now with the tool outputs added
			// to the dialogue.
			continue
		case "content_filter":
			return "", ErrContentFilter
		case "function_call":
			return "", fmt.Errorf("%w: deprecated function call returned by API", ErrUnexpectedResponse)

			// On "stop" or "length", we continue to return the response.
		}

		response = choice.Message.Content
		// Add the response from the AI to the dialogue.
		c.Dialogue = append(c.Dialogue, Message{choice.Message.ToParam()})
		return response, nil
	}
}

// Exchange adds a message from the user to the dialogue and asks the AI to
// generate a response. If there was an error, the dialogue is not modified.
func (c *Chat) Exchange(content string) (response string, err error) {
	if content == "" {
		return "", fmt.Errorf("empty content")
	}
	var dlen = len(c.Dialogue)
	// Add the user's message to the dialogue.
	c.UserSaid(content)
	if resp, err := c.Talk(); err != nil {
		// Reset the dialogue to how it was before the call to Exchange.
		c.Dialogue = c.Dialogue[:dlen]
		return "", err
	} else {
		return resp, nil
	}
}

// MustExchange is like Exchange, but panics if there was an error. It is not
// recommended for normal use, but can be convenient for quick hacks when
// testing things out and running your program manually from command line.
func (c *Chat) MustExchange(content string) string {
	var resp, err = c.Exchange(content)
	if err != nil {
		panic(fmt.Sprintf("Chat error: %v\n", err))
	}
	return resp
}

// AssistantSaid adds a message to the dialogue as if said by the AI.
func (c *Chat) AssistantSaid(msg string) {
	c.Dialogue = append(c.Dialogue, Message{openai.AssistantMessage(msg)})
}

// UserSaid adds a message to the dialogue said by the user.
func (c *Chat) UserSaid(msg string) {
	c.Dialogue = append(c.Dialogue, Message{openai.UserMessage(msg)})
}

// ExampleExchange is a convenience function that adds a message from the user
// and a response from the AI to the dialogue. It can be used to guide the AI
// to respond in a certain way.
func (c *Chat) ExampleExchange(input, response string) {
	c.UserSaid(input)
	c.AssistantSaid(response)
}

// Instruction adds a message to the dialogue as from the "system". This is
// typically used to give the AI instructions, for example what role it should
// emulate.
func (c *Chat) Instruction(txt string) {
	c.Dialogue = append(c.Dialogue, Message{openai.SystemMessage(txt)})
}
