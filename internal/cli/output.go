package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

// Response es el envelope estable que consumen scripts y agentes con --json.
type Response[T any] struct {
	OK    bool       `json:"ok"`
	Data  *T         `json:"data,omitempty"`
	Error *ErrorBody `json:"error,omitempty"`
}

// ErrorBody describe un fallo con su código estable y su mensaje legible.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ExitCode mapea de forma determinista los errores de core a exit codes.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, core.ErrInvalidInput), errors.Is(err, core.ErrNoWorkspace):
		return 2
	case errors.Is(err, core.ErrNotFound):
		return 3
	case errors.Is(err, core.ErrConflict):
		return 4
	case errors.Is(err, core.ErrLocked):
		return 5
	default:
		return 1
	}
}

// errorCode devuelve el código JSON asociado al error.
func errorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, core.ErrInvalidInput):
		return "INVALID_INPUT"
	case errors.Is(err, core.ErrNoWorkspace):
		return "NO_WORKSPACE"
	case errors.Is(err, core.ErrNotFound):
		return "NOT_FOUND"
	case errors.Is(err, core.ErrConflict):
		return "CONFLICT"
	case errors.Is(err, core.ErrLocked):
		return "LOCKED"
	default:
		return "INTERNAL"
	}
}

// writeResponse emite el envelope de éxito con el payload indicado.
func writeResponse[T any](cmd *cobra.Command, data T) error {
	return writeJSON(cmd.OutOrStdout(), Response[T]{OK: true, Data: &data})
}

// writeJSON serializa cualquier valor con indentación estable.
func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode json output: %w", err)
	}
	return nil
}

// writeTable imprime una tabla legible separada por tabs.
func writeTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, strings.Join(headers, "\t")); err != nil {
		return fmt.Errorf("write table header: %w", err)
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(tw, strings.Join(row, "\t")); err != nil {
			return fmt.Errorf("write table row: %w", err)
		}
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("flush table: %w", err)
	}
	return nil
}

// writeKeyValues imprime pares etiqueta/valor alineados.
func writeKeyValues(w io.Writer, pairs [][2]string) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, pair := range pairs {
		if _, err := fmt.Fprintf(tw, "%s:\t%s\n", pair[0], pair[1]); err != nil {
			return fmt.Errorf("write field %q: %w", pair[0], err)
		}
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("flush key/value output: %w", err)
	}
	return nil
}

// writeMarkdown emite "# <KEY>: <TITLE>\n\n<BODY>" para los comandos --md.
func writeMarkdown(w io.Writer, key, title string, body *string) error {
	if _, err := fmt.Fprintf(w, "# %s: %s\n\n", key, title); err != nil {
		return fmt.Errorf("write markdown header: %w", err)
	}
	if body == nil {
		return nil
	}
	if _, err := io.WriteString(w, *body); err != nil {
		return fmt.Errorf("write markdown body: %w", err)
	}
	if !strings.HasSuffix(*body, "\n") {
		if _, err := io.WriteString(w, "\n"); err != nil {
			return fmt.Errorf("write markdown trailer: %w", err)
		}
	}
	return nil
}
