package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"os"
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

type Instance interface {
	InitConfig(configFile string) error
	InitConfigFromBytes(content []byte) error
	AddInput(InputConverter)
	AddOutput(OutputConverter)
	ResetInput()
	ResetOutput()
	RunInput(Container) error
	RunOutput(Container) error
	Run() error
}

type instance struct {
	input  []InputConverter
	output []OutputConverter
}

func NewInstance() (Instance, error) {
	return &instance{
		input:  make([]InputConverter, 0),
		output: make([]OutputConverter, 0),
	}, nil
}

func (i *instance) InitConfig(configFile string) error {
	var content []byte
	var err error
	configFile = strings.TrimSpace(configFile)
	if strings.HasPrefix(strings.ToLower(configFile), "http://") || strings.HasPrefix(strings.ToLower(configFile), "https://") {
		content, err = GetRemoteURLContent(configFile)
	} else {
		content, err = os.ReadFile(configFile)
	}
	if err != nil {
		return err
	}

	return i.InitConfigFromBytes(content)
}

func (i *instance) InitConfigFromBytes(content []byte) error {
	var cfg *config

	// Support JSON with comments and trailing commas
	content, _ = hujson.Standardize(content)

	if err := json.Unmarshal(content, &cfg); err != nil {
		return err
	}
	if cfg == nil {
		return errors.New("configuration must be a JSON object")
	}
	if n := slices.Index(cfg.Input, nil); n >= 0 {
		return fmt.Errorf("input[%d] must not be null", n)
	}
	if n := slices.Index(cfg.Output, nil); n >= 0 {
		return fmt.Errorf("output[%d] must not be null", n)
	}

	for _, input := range cfg.Input {
		i.input = append(i.input, input.converter)
	}

	for _, output := range cfg.Output {
		i.output = append(i.output, output.converter)
	}

	return nil
}

func (i *instance) AddInput(ic InputConverter) {
	i.input = append(i.input, ic)
}

func (i *instance) AddOutput(oc OutputConverter) {
	i.output = append(i.output, oc)
}

func (i *instance) ResetInput() {
	i.input = make([]InputConverter, 0)
}

func (i *instance) ResetOutput() {
	i.output = make([]OutputConverter, 0)
}

func (i *instance) RunInput(container Container) error {
	var err error
	for _, ic := range i.input {
		container, err = ic.Input(container)
		if err != nil {
			return err
		}
	}

	return nil
}

func (i *instance) RunOutput(container Container) error {
	for rest := i.output; len(rest) > 0; {
		// Let the work of consecutive converters overlap if they support it
		n := slices.IndexFunc(rest, func(oc OutputConverter) bool {
			_, ok := oc.(StepOutputConverter)
			return !ok
		})
		if n < 0 {
			n = len(rest)
		}

		if n > 0 {
			if err := RunOutputSteps(outputSteps(rest[:n], container)); err != nil {
				return err
			}
			rest = rest[n:]
			continue
		}

		// Other converters may do anything, so run them on their own
		if err := rest[0].Output(container); err != nil {
			return err
		}
		rest = rest[1:]
	}

	return nil
}

// outputSteps returns the steps of all converters, which must implement StepOutputConverter.
func outputSteps(converters []OutputConverter, container Container) iter.Seq[OutputStep] {
	return func(yield func(OutputStep) bool) {
		for _, oc := range converters {
			for step := range oc.(StepOutputConverter).OutputSteps(container) {
				if !yield(step) {
					return
				}
			}
		}
	}
}

func (i *instance) Run() error {
	if len(i.input) == 0 || len(i.output) == 0 {
		return errors.New("input type and output type must be specified")
	}

	container := NewContainer()

	if err := i.RunInput(container); err != nil {
		return err
	}

	if err := i.RunOutput(container); err != nil {
		return err
	}

	return nil
}
