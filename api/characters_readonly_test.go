package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sagalore/sagalore/internal/contract"
)

func TestCharacterWritesComeFromSync(t *testing.T) {
	resetDB(t)
	srv := httptest.NewServer((&Server{store: NewStore(testPool), adminToken: "admin-test"}).Handler())
	t.Cleanup(srv.Close)
	admin := apiClient{base: srv.URL, token: "admin-test", http: srv.Client()}
	ownerRec, ownerToken := devSession(t, "bnet-owner", "Owner#1", "Owner")
	_, otherToken := devSession(t, "bnet-other", "Other#2", "Other")
	owner := apiClient{base: srv.URL, token: ownerToken, http: srv.Client()}
	other := apiClient{base: srv.URL, token: otherToken, http: srv.Client()}

	var denied contract.ErrorBody
	resp, err := admin.do(http.MethodPost, "/v1/admin/characters", map[string]any{
		"player_id": ownerRec.ID, "name": "Magni", "realm": "Everlook",
		"race": "Dwarf", "class": "Paladin", "level": 12,
	}, &denied)
	if err != nil || resp.StatusCode != http.StatusForbidden || denied.Error != "character_readonly" {
		t.Fatalf("admin create %d %+v %v", statusOf(resp), denied, err)
	}

	ch := syncCharacter(t, owner, "Magni", "Everlook", "Dwarf", "Paladin", 12)
	if ch.Level != 12 || ch.Name != "Magni" {
		t.Fatalf("sync %+v", ch)
	}

	resp, err = admin.do(http.MethodPatch, "/v1/admin/characters/"+ch.ID, map[string]any{"level": 80}, &denied)
	if err != nil || resp.StatusCode != http.StatusForbidden || denied.Error != "character_readonly" {
		t.Fatalf("admin patch %d %+v %v", statusOf(resp), denied, err)
	}
	resp, err = admin.do(http.MethodDelete, "/v1/admin/characters/"+ch.ID, nil, &denied)
	if err != nil || resp.StatusCode != http.StatusForbidden || denied.Error != "character_readonly" {
		t.Fatalf("admin delete %d %+v %v", statusOf(resp), denied, err)
	}

	var listed struct {
		Characters []contract.Character `json:"characters"`
	}
	resp, err = admin.do(http.MethodGet, "/v1/admin/characters", nil, &listed)
	if err != nil || resp.StatusCode != http.StatusOK || len(listed.Characters) != 1 {
		t.Fatalf("admin list %d %+v %v", statusOf(resp), listed, err)
	}

	var patched contract.Character
	resp, err = owner.do(http.MethodPatch, "/v1/characters/"+ch.ID, map[string]any{
		"level": 40, "name": "NotMagni",
	}, &denied)
	if err != nil || resp.StatusCode != http.StatusForbidden || denied.Error != "character_readonly" {
		t.Fatalf("owner identity patch %d %+v %v", statusOf(resp), denied, err)
	}

	resp, err = owner.do(http.MethodPatch, "/v1/characters/"+ch.ID, map[string]any{
		"backstory": "Left Ironforge with a hammer.",
	}, &patched)
	if err != nil || resp.StatusCode != http.StatusOK || patched.Backstory != "Left Ironforge with a hammer." || patched.Level != 12 || patched.Name != "Magni" {
		t.Fatalf("backstory %+v %d %v", patched, statusOf(resp), err)
	}

	resp, err = other.do(http.MethodPatch, "/v1/characters/"+ch.ID, map[string]any{
		"backstory": "stolen",
	}, &denied)
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("other owner %d %+v %v", statusOf(resp), denied, err)
	}

	again := syncCharacter(t, owner, "Magni", "Everlook", "Dwarf", "Paladin", 13)
	if again.ID != ch.ID || again.Level != 13 || again.Backstory != "Left Ironforge with a hammer." {
		t.Fatalf("sync must keep backstory and update level: %+v", again)
	}
	if strings.TrimSpace(again.BattleTag) == "" {
		t.Fatal("synced character lost its account")
	}
}

func TestCompletionDoesNotRewriteCharacter(t *testing.T) {
	resetDB(t)
	srv := httptest.NewServer((&Server{store: NewStore(testPool), adminToken: "admin-test"}).Handler())
	t.Cleanup(srv.Close)
	player, token := devSession(t, "bnet-play", "Player#9", "Player")
	devGroup(t, player.ID, "tutorial", "Tutorial")
	client := apiClient{base: srv.URL, token: token, http: srv.Client()}
	ch := syncCharacter(t, client, "Magni", "Everlook", "Dwarf", "Paladin", 12)

	var saga contract.Quest
	resp, err := client.do(http.MethodPost, "/v1/sagas", map[string]any{
		"title": "A walk", "party": true,
		"objectives": []map[string]any{{"id": "go", "type": "go", "text": "Stand in Goldshire", "zone": "Elwynn Forest"}},
	}, &saga)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("saga %d %v", statusOf(resp), err)
	}
	var done contract.CompletionResponse
	resp, err = client.do(http.MethodPost, "/v1/complete", contract.CompletionRequest{
		CharacterID: ch.ID, QuestID: saga.ID, QuestVersion: 1, BattleTag: "Player#9",
		Level: 80, Race: "Night Elf", Class: "Druid",
	}, &done)
	if err != nil || resp.StatusCode != http.StatusOK || !done.Completed {
		t.Fatalf("complete %+v %d %v", done, statusOf(resp), err)
	}
	if done.CharacterRace != "Dwarf" || done.CharacterClass != "Paladin" || done.CharacterLevel != 12 {
		t.Fatalf("completion response used the request identity %+v", done)
	}

	stored, err := NewStore(testPool).GetCharacter(context.Background(), ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Level != 12 || stored.Race != "Dwarf" || stored.Class != "Paladin" || stored.Name != "Magni" || stored.Realm != "Everlook" {
		t.Fatalf("completion rewrote the character %+v", stored)
	}

	var lvl contract.LevelResponse
	resp, err = client.do(http.MethodPost, "/v1/level", contract.LevelRequest{
		CharacterID: ch.ID, BattleTag: "Player#9", Level: 13,
	}, &lvl)
	if err != nil || resp.StatusCode != http.StatusOK || !lvl.Changed || lvl.Level != 13 {
		t.Fatalf("level sync %+v %d %v", lvl, statusOf(resp), err)
	}
	stored, err = NewStore(testPool).GetCharacter(context.Background(), ch.ID)
	if err != nil || stored.Level != 13 || stored.Race != "Dwarf" {
		t.Fatalf("level sync %+v %v", stored, err)
	}
}

func TestAcceptExistingCharacterDoesNotEditIdentity(t *testing.T) {
	resetDB(t)
	srv := httptest.NewServer((&Server{store: NewStore(testPool)}).Handler())
	t.Cleanup(srv.Close)
	owner, ownerToken := devSession(t, "bnet-owner", "Owner#1", "Owner")
	group := devGroup(t, owner.ID, "friends", "Friends")
	_, guestToken := devSession(t, "bnet-guest", "Guest#9", "Guest")
	ownerAPI := apiClient{base: srv.URL, token: ownerToken, http: srv.Client()}
	guestAPI := apiClient{base: srv.URL, token: guestToken, http: srv.Client()}
	ch := syncCharacter(t, guestAPI, "Magni", "Everlook", "Dwarf", "Paladin", 12)
	if ch.Participating {
		t.Fatal("sync must not opt a new character into friend groups")
	}

	var inv contract.Invite
	resp, err := ownerAPI.do(http.MethodPost, "/v1/groups/"+group.ID+"/invites", map[string]string{
		"name": "Magni", "realm": "Everlook", "battletag": "Guest#9",
	}, &inv)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("invite %d %v", statusOf(resp), err)
	}
	resp, err = guestAPI.do(http.MethodPost, "/v1/invites/"+inv.ID+"/accept", map[string]string{}, nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("accept %d %v", statusOf(resp), err)
	}
	got, err := NewStore(testPool).GetCharacter(context.Background(), ch.ID)
	if err != nil || !got.Participating || got.Level != 12 || got.Race != "Dwarf" || got.Name != "Magni" {
		t.Fatalf("accept edited identity %+v %v", got, err)
	}

	var off contract.Character
	resp, err = guestAPI.do(http.MethodPatch, "/v1/characters/"+ch.ID, map[string]any{"participating": false}, &off)
	if err != nil || resp.StatusCode != http.StatusOK || off.Participating {
		t.Fatalf("opt out %+v %d %v", off, statusOf(resp), err)
	}
	again := syncCharacter(t, guestAPI, "Magni", "Everlook", "Dwarf", "Paladin", 14)
	if again.Participating || again.Level != 14 {
		t.Fatalf("later sync must keep participating off and apply the level: %+v", again)
	}
}
