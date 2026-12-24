package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func (a *app) authCommand() *cobra.Command {
	return groupCommand("auth", "Work with the router login", a.authCheckCommand())
}

func (a *app) authCheckCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Check that the router accepts the login",
		Args:  exactArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			err := a.session(cmd, func(context.Context, routerClient) error { return nil })
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(a.out, "login OK")
			return err
		},
	}
}
