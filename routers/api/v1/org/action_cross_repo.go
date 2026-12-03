// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package org

import (
	"net/http"
	"slices"

	actions_model "gitea.dev/models/actions"
	repo_model "gitea.dev/models/repo"
	api "gitea.dev/modules/structs"
	"gitea.dev/modules/util"
	"gitea.dev/services/context"
)

// The organization's list of repositories its other repositories' jobs may
// read, which until now only Gitea's own settings page could change. A
// surface that serves the organization's Actions settings without that page
// -- RiaHub, whose training jobs read datasets kept in another repository --
// had no way to put one on it.

func crossRepoTargets(ctx *context.APIContext, ids []int64) []*api.ActionsCrossRepoTarget {
	targets := make([]*api.ActionsCrossRepoTarget, 0, len(ids))
	for _, id := range ids {
		repo, err := repo_model.GetRepositoryByID(ctx, id)
		// A repository deleted or moved away since it was listed reads no
		// longer as this organization's, so it is not reported as one.
		if err != nil || repo.OwnerID != ctx.Org.Organization.ID {
			continue
		}
		targets = append(targets, &api.ActionsCrossRepoTarget{ID: repo.ID, Name: repo.Name})
	}
	return targets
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
	ctx.JSON(http.StatusOK, crossRepoTargets(ctx, cfg.AllowedCrossRepoIDs))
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
	cfg, err := actions_model.GetOwnerActionsConfig(ctx, org.ID)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	if allowed && !slices.Contains(cfg.AllowedCrossRepoIDs, repo.ID) {
		cfg.AllowedCrossRepoIDs = append(cfg.AllowedCrossRepoIDs, repo.ID)
	} else if !allowed {
		cfg.AllowedCrossRepoIDs = util.SliceRemoveAll(cfg.AllowedCrossRepoIDs, repo.ID)
	}
	if err := actions_model.SetOwnerActionsConfig(ctx, org.ID, cfg); err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	ctx.Status(http.StatusNoContent)
}
