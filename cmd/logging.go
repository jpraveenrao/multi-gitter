package cmd

import (
	"fmt"
	"os"
"path/filepath"
"strings"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"

	internallog "github.com/lindell/multi-gitter/internal/log"
	"github.com/lindell/multi-gitter/internal/multigitter/terminal"
)

func configureLogging(cmd *cobra.Command, logFile string) {
	flags := cmd.Flags()

	flags.StringP("log-level", "L", "info", "The level of logging that should be made. Available values: trace, debug, info, error.")
	_ = cmd.RegisterFlagCompletionFunc("log-level", func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{"trace", "debug", "info", "error"}, cobra.ShellCompDirectiveDefault
	})

	flags.StringP("log-format", "", "text", `The formatting of the logs. Available values: text, json, json-pretty.`)
	_ = cmd.RegisterFlagCompletionFunc("log-format", func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{"text", "json", "json-pretty"}, cobra.ShellCompDirectiveDefault
	})

	flags.StringP("log-file", "", logFile, `The file where all logs should be printed to. "-" means stdout.`)

	flags.BoolP("plain-output", "", false, `Don't use any terminal formatting when printing the output.`)
}

func logFlagInit(cmd *cobra.Command, _ []string) error {
	// Parse and set log level
	strLevel, _ := cmd.Flags().GetString("log-level")
	logLevel, err := log.ParseLevel(strLevel)
	if err != nil {
		return fmt.Errorf("invalid log-level: %s", strLevel)
	}
	log.SetLevel(logLevel)

	// Set how custom terminal formatting is handled
	plainOutput, _ := cmd.Flags().GetBool("plain-output")
	terminal.DefaultPrinter.Plain = plainOutput

	// Parse and set the log format
	strFormat, _ := cmd.Flags().GetString("log-format")

	var formatter log.Formatter
	switch strFormat {
	case "text":
		formatter = &log.TextFormatter{
			DisableColors: plainOutput,
		}
	case "json":
		formatter = &log.JSONFormatter{}
	case "json-pretty":
		if plainOutput {
			return errors.New("can't use json-pretty logs with with plain-output")
		}
		formatter = &log.JSONFormatter{
			PrettyPrint: true,
		}
	default:
		return fmt.Errorf(`unknown log-format "%s"`, strFormat)
	}

	// Make sure sensitive data is censored before logging them
	var censorItems []internallog.CensorItem
	if token, err := getToken(cmd.Flags()); err == nil && token != "" {
		censorItems = append(censorItems, internallog.CensorItem{
			Sensitive:   token,
			Replacement: "<TOKEN>",
		})
	}

	log.SetFormatter(internallog.NewCensorFormatter(formatter, censorItems...))

	// Set the output (file)
	strFile, _ := cmd.Flags().GetString("log-file")
	if strFile == "" {
		log.SetOutput(nopWriter{})
	} else if strFile != "-" {
		// Validate and normalize log file path to prevent path traversal
		cleanPath := filepath.Clean(strFile)
		if filepath.IsAbs(cleanPath) {
		 return errors.Errorf("absolute paths are not allowed for log-file")
		}
		baseDir, err := os.Getwd()
		if err != nil {
		 return errors.Wrap(err, "could not determine working directory")
		}
		absTarget, err := filepath.Abs(cleanPath)
		if err != nil {
		 return errors.Wrapf(err, "could not resolve log-file path %s", strFile)
		}
		rel, err := filepath.Rel(baseDir, absTarget)
		if err != nil {
		 return errors.Wrap(err, "could not compute relative path for log-file")
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		 return errors.Errorf("log-file must be within the current working directory")
		}
		ext := strings.ToLower(filepath.Ext(cleanPath))
		if ext != ".log" && ext != ".txt" {
		 return errors.Errorf("invalid log-file extension: %s (allowed: .log, .txt)", ext)
		}
		if err := os.MkdirAll(filepath.Dir(absTarget), 0o750); err != nil {
		 return errors.Wrap(err, "could not create log-file directory")
		}
		file, err := os.OpenFile(absTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
		 return errors.Wrapf(err, "could not open log-file %s", strFile)
		}
		log.SetOutput(file)
	}

	return nil
}
