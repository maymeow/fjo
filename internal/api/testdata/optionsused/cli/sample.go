package cli

import "github.com/maymeow/fjo/internal/api"

type createOptions struct {
	payload api.CreateReleaseOptions
}

type wrap struct {
	api.PullSearch
}

func compositesAndCopies() {
	_ = api.RepoSearch{Sort: "updated"}
	var search api.PullSearch
	s := search
	s.Labels = nil
	var opts createOptions
	_ = &opts.payload.Name
	payload := opts.payload
	payload.TagName = "v1"
	_ = api.CreateRepoOptions{Name: "x"}
}

func a() {
	var payload api.CreateIssueOptions
	_ = payload
}

func b(payload api.EditIssueOptions) {
	payload.Title = nil
}

func c(p *api.EditIssueOptions) {
	p.Body = nil
}

func d() {
	p := &api.EditIssueOptions{}
	p.State = nil
}

func w(x *wrap) {
	x.Draft = true
}
