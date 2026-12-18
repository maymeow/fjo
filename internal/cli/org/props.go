package org

import "github.com/spf13/cobra"

// orgProps holds the organization property flags shared by create and edit.
type orgProps struct {
	fullName       string
	description    string
	website        string
	location       string
	email          string
	visibility     string
	adminChangeCHT bool
}

// addOrgPropertyFlags registers the seven organization property flags on cmd.
func addOrgPropertyFlags(cmd *cobra.Command, o *orgProps) {
	fl := cmd.Flags()
	fl.StringVar(&o.fullName, "full-name", "", "Display name of the organization")
	fl.StringVar(&o.description, "description", "", "Organization description")
	fl.StringVar(&o.website, "website", "", "Organization website URL")
	fl.StringVar(&o.location, "location", "", "Organization location")
	fl.StringVar(&o.email, "email", "", "Public contact email of the organization")
	fl.StringVar(&o.visibility, "visibility", "", `Visibility: "public", "limited" or "private"`)
	fl.BoolVar(&o.adminChangeCHT, "repo-admin-change-team-access", false, "Repository admins may change team access")
}
