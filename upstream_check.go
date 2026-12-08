//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package main

// Fork-only: warns when the upstream installer has commits this build doesn't include,
// as a reminder to merge upstream/main into the fork.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"vencordinstaller/buildinfo"

	g "github.com/AllenDang/giu"
)

const (
	UpstreamInstallerOwner  = "Vencord"
	UpstreamInstallerRepo   = "Installer"
	UpstreamInstallerBranch = "main"
	ForkInstallerOwner      = "TomW1605"
	ForkInstallerRepo       = "VencordInstaller"
)

var (
	upstreamBehindBy      atomic.Int64
	upstreamNoticeHidden  bool
	upstreamCompareWebUrl string
)

// StartUpstreamCheck asks GitHub how many upstream commits this build's commit is missing.
func StartUpstreamCheck() {
	hash := buildinfo.InstallerGitHash
	if hash == "" || hash == buildinfo.VersionUnknown {
		Log.Debug("Skipping upstream check as this build has no commit hash")
		return
	}

	// Lists the upstream commits missing from this build.
	upstreamCompareWebUrl = fmt.Sprintf(
		"https://github.com/%s/%s/compare/%s...%s:%s:%s",
		ForkInstallerOwner, ForkInstallerRepo, hash,
		UpstreamInstallerOwner, UpstreamInstallerRepo, UpstreamInstallerBranch,
	)

	go func() {
		behind, err := fetchUpstreamBehindBy(hash)
		if err != nil {
			Log.Warn("Failed to check upstream installer for new commits:", err)
			return
		}

		Log.Debug("Build", hash, "is", behind, "commit(s) behind upstream")
		upstreamBehindBy.Store(int64(behind))
		if behind > 0 {
			g.Update()
		}
	}()
}

func fetchUpstreamBehindBy(hash string) (int, error) {
	// base = upstream branch, head = this build's commit in the fork, so behind_by counts
	// upstream commits the build lacks. per_page=1 keeps the commit list in the response small.
	url := fmt.Sprintf(
		"https://api.github.com/repos/%s/%s/compare/%s...%s:%s?per_page=1",
		UpstreamInstallerOwner, UpstreamInstallerRepo, UpstreamInstallerBranch, ForkInstallerOwner, hash,
	)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()

	if res.StatusCode >= 300 {
		return 0, errors.New(res.Status)
	}

	var data struct {
		BehindBy int `json:"behind_by"`
	}
	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		return 0, err
	}
	return data.BehindBy, nil
}

// renderUpstreamNotice shows a card while this build is behind upstream; it renders nothing otherwise.
func renderUpstreamNotice() g.Widget {
	behind := upstreamBehindBy.Load()
	if behind <= 0 || upstreamNoticeHidden {
		return g.Layout{}
	}

	commits := strconv.FormatInt(behind, 10) + Ternary(behind == 1, " new commit", " new commits")

	return g.Layout{
		renderCalloutCard(
			"UpstreamNoticeCard",
			ThemeAccentBlue,
			ThemeBgVisualBlue,
			"Upstream installer has "+commits,
			UpstreamInstallerOwner+"/"+UpstreamInstallerRepo+" has changes this build doesn't include. "+
				"Merge upstream/"+UpstreamInstallerBranch+" into the fork and rebuild.",
			fontSemiBold(18).style().To(
				g.Row(
					accentButton("View changes", ThemeAccentBlue, scaled(160), scaled(34), false, "Open the upstream commits on GitHub", func() {
						g.OpenURL(upstreamCompareWebUrl)
					}),
					secondaryButton("Dismiss", scaled(115), scaled(34), false, "Hide until the installer is reopened", func() {
						upstreamNoticeHidden = true
					}),
				),
			),
		),
		g.Dummy(0, scaled(16)),
	}
}
