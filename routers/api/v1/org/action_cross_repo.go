// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package org

import (
	stdctx "context"
	"fmt"
	"net/http"
	"slices"

	actions_model "gitea.dev/models/actions"
	repo_model "gitea.dev/models/repo"
	"gitea.dev/modules/globallock"
	api "gitea.dev/modules/structs"
	"gitea.dev/modules/util"
	"gitea.dev/services/context"
)

// The organization's list of repositories its other repositories' jobs may
// read, which until now only Gitea's own settings page could change. A
// surface that serves the organization's Actions settings without that page
// -- RiaHub, whose training jobs read datasets kept in another repository --
// had no way to put one on it.

// crossRepoTargets reads the listed repositories in one query. One deleted
// or moved away since it was listed is no longer this organization's, so
// it is not reported; a query that fails is an error, not an empty list,
// since the repositories it would have named are still allowed.
func crossRepoTargets(ctx *context.APIContext, ids []int64) ([]*api.ActionsCrossRepoTarget, error) {
	repos, err := repo_model.GetOwnerRepositoriesByIDs(ctx, ctx.Org.Organization.ID, ids)
	if err != nil {
		return nil, err
	}
	targets := make([]*api.ActionsCrossRepoTarget, 0, len(repos))
	for _, repo := range repos {
		targets = append(targets, &api.ActionsCrossRepoTarget{ID: repo.ID, Name: repo.Name})
	}
	return targets, nil
}

// ListActionsCrossRepoAccess lists the repositories other repositories' jobs may read
func ListActionsCrossRepoAccess(ctx *context.APIContext) {
	// swagger:operation GET /orgs/{org}/actions/cross-repo-access organization orgListActionsCrossRepoAccess
	// ---
	// summary: List the repositories this organization's other repositories' Actions jobs may read
	// produces:
	// - application/json
	// parameters:
	// - name: org
	//   in: path
	//   description: name of the organization
	//   type: string
	//   required: true
	// responses:
	//   "200":
	//     "$ref": "#/responses/ActionsCrossRepoTargetList"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	cfg, err := actions_model.GetOwnerActionsConfig(ctx, ctx.Org.Organization.ID)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	targets, err := crossRepoTargets(ctx, cfg.AllowedCrossRepoIDs)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	ctx.JSON(http.StatusOK, targets)
}

// AddActionsCrossRepoAccess lets the organization's other repositories' jobs read one repository
func AddActionsCrossRepoAccess(ctx *context.APIContext) {
	// swagger:operation PUT /orgs/{org}/actions/cross-repo-access/{repo} organization orgAddActionsCrossRepoAccess
	// ---
	// summary: Let this organization's other repositories' Actions jobs read one of its repositories
	// produces:
	// - application/json
	// parameters:
	// - name: org
	//   in: path
	//   description: name of the organization
	//   type: string
	//   required: true
	// - name: repo
	//   in: path
	//   description: name of one of the organization's repositories
	//   type: string
	//   required: true
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	setCrossRepoAccess(ctx, true)
}

// RemoveActionsCrossRepoAccess stops the organization's other repositories' jobs reading one repository
func RemoveActionsCrossRepoAccess(ctx *context.APIContext) {
	// swagger:operation DELETE /orgs/{org}/actions/cross-repo-access/{repo} organization orgRemoveActionsCrossRepoAccess
	// ---
	// summary: Stop this organization's other repositories' Actions jobs reading one of its repositories
	// produces:
	// - application/json
	// parameters:
	// - name: org
	//   in: path
	//   description: name of the organization
	//   type: string
	//   required: true
	// - name: repo
	//   in: path
	//   description: name of one of the organization's repositories
	//   type: string
	//   required: true
	// responses:
	//   "204":
	//     "$ref": "#/responses/empty"
	//   "403":
	//     "$ref": "#/responses/forbidden"
	//   "404":
	//     "$ref": "#/responses/notFound"
	setCrossRepoAccess(ctx, false)
}

func setCrossRepoAccess(ctx *context.APIContext, allowed bool) {
	org := ctx.Org.Organization
	repo, err := repo_model.GetRepositoryByName(ctx, org.ID, ctx.PathParam("repo"))
	if err != nil {
		if repo_model.IsErrRepoNotExist(err) {
			ctx.APIErrorNotFound()
			return
		}
		ctx.APIErrorInternal(err)
		return
	}
	// The whole configuration is saved at once, so two changes made together
	// must not each save what they read before the other: a removal could
	// otherwise be undone by an addition that read the list before it.
	key := fmt.Sprintf("actions_owner_config_%d", org.ID)
	err = globallock.LockAndDo(ctx, key, func(ctx stdctx.Context) error {
		cfg, err := actions_model.GetOwnerActionsConfig(ctx, org.ID)
		if err != nil {
			return err
		}
		if allowed && !slices.Contains(cfg.AllowedCrossRepoIDs, repo.ID) {
			cfg.AllowedCrossRepoIDs = append(cfg.AllowedCrossRepoIDs, repo.ID)
		} else if !allowed {
			cfg.AllowedCrossRepoIDs = util.SliceRemoveAll(cfg.AllowedCrossRepoIDs, repo.ID)
		}
		return actions_model.SetOwnerActionsConfig(ctx, org.ID, cfg)
	})
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	ctx.Status(http.StatusNoContent)
}
