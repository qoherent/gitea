// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"testing"

	actions_model "gitea.dev/models/actions"
	auth_model "gitea.dev/models/auth"
	api "gitea.dev/modules/structs"
	"gitea.dev/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An organization's owners -- and only they, as on Gitea's own settings
// page -- set which of its repositories its other
// repositories' jobs may read without Gitea's own settings page, and nobody
// outside the organization learns or changes the list.
func TestAPIOrgActionsCrossRepoAccess(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	owner := getUserToken(t, "user2", auth_model.AccessTokenScopeWriteOrganization)
	const base = "/api/v1/orgs/org3/actions/cross-repo-access"

	listed := func() []string {
		req := NewRequest(t, "GET", base).AddTokenAuth(owner)
		targets := DecodeJSON(t, MakeRequest(t, req, http.StatusOK), &[]*api.ActionsCrossRepoTarget{})
		names := []string{}
		for _, target := range *targets {
			names = append(names, target.Name)
		}
		return names
	}
	assert.Empty(t, listed())

	MakeRequest(t, NewRequest(t, "PUT", base+"/repo3").AddTokenAuth(owner), http.StatusNoContent)
	MakeRequest(t, NewRequest(t, "PUT", base+"/repo3").AddTokenAuth(owner), http.StatusNoContent)
	assert.Equal(t, []string{"repo3"}, listed())
	// The list the access check reads, not only the answer above.
	cfg, err := actions_model.GetOwnerActionsConfig(t.Context(), 3)
	require.NoError(t, err)
	assert.Equal(t, []int64{3}, cfg.AllowedCrossRepoIDs)

	MakeRequest(t, NewRequest(t, "PUT", base+"/no-such-repo").AddTokenAuth(owner), http.StatusNotFound)
	// Another owner's repository is not this organization's to list.
	MakeRequest(t, NewRequest(t, "PUT", base+"/repo1").AddTokenAuth(owner), http.StatusNotFound)

	outsider := getUserToken(t, "user5", auth_model.AccessTokenScopeWriteOrganization)
	resp := MakeRequest(t, NewRequest(t, "GET", base).AddTokenAuth(outsider), NoExpectedStatus)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, resp.Code)
	resp = MakeRequest(t, NewRequest(t, "DELETE", base+"/repo3").AddTokenAuth(outsider), NoExpectedStatus)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, resp.Code)

	// A member who is not an owner -- even one whose team manages the
	// organization's Actions -- may not open its repositories to jobs.
	var team api.Team
	req := NewRequestWithJSON(t, http.MethodPost, "/api/v1/orgs/org3/teams", api.CreateTeamOption{
		Name:       "ci",
		Permission: "read",
		UnitsMap:   map[string]string{"repo.actions": "write"},
	}).AddTokenAuth(owner)
	DecodeJSON(t, MakeRequest(t, req, http.StatusCreated), &team)
	MakeRequest(t, NewRequest(t, http.MethodPut, fmt.Sprintf("/api/v1/teams/%d/members/user4", team.ID)).
		AddTokenAuth(owner), http.StatusNoContent)
	member := getUserToken(t, "user4", auth_model.AccessTokenScopeWriteOrganization)
	// The delegation took: the member manages the organization's runners.
	MakeRequest(t, NewRequest(t, "GET", "/api/v1/orgs/org3/actions/runners").AddTokenAuth(member), http.StatusOK)
	resp = MakeRequest(t, NewRequest(t, "GET", base).AddTokenAuth(member), NoExpectedStatus)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, resp.Code)
	resp = MakeRequest(t, NewRequest(t, "PUT", base+"/repo5").AddTokenAuth(member), NoExpectedStatus)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, resp.Code)

	MakeRequest(t, NewRequest(t, "DELETE", base+"/repo3").AddTokenAuth(owner), http.StatusNoContent)
	assert.Empty(t, listed())
}
