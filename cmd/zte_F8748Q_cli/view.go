package main

import (
	"context"

	"github.com/spf13/cobra"
)

// viewCommand is a command that only reads something, then prints it as JSON or
// with show.
func viewCommand[T any](a *app, use, short string, load func(routerClient, context.Context) (T, error), show func(T) error) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			var value T
			err := a.session(cmd, func(ctx context.Context, c routerClient) (err error) {
				value, err = load(c, ctx)
				return err
			})
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(a.out, value)
			}
			return show(value)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}
