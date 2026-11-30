package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sagalore/sagalore/internal/contract"
)

func TestOwnerDeleteGroup(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	store := NewStore(testPool)
	srv := httptest.NewServer((&Server{store: store, adminToken: "admin-test"}).Handler())
	t.Cleanup(srv.Close)

	owner, ownerToken := devSession(t, "bnet-owner", "Owner#1", "Owner")
	member, _ := devSession(t, "bnet-member", "Member#2", "Member")
	_, outsiderToken := devSession(t, "bnet-out", "Outsider#3", "Outsider")
	group := devGroup(t, owner.ID, "friends", "Friends")
	joinGroup(t, group.ID, member.ID)
	side := devGroup(t, owner.ID, "side", "Side")
	keeper := devGroup(t, owner.ID, "keepers", "Keepers")

	char, err := store.UpsertCharacter(ctx, owner.ID, contract.CharacterUpsert{
		Name: "Magni", Realm: "Everlook", Level: 10, BattleTag: "Owner#1",
	})
	if err != nil {
		t.Fatal(err)
	}
	quest, err := store.CreateQuest(ctx, QuestInput{
		Title: "A walk", Description: "Go outside.", CreatedBy: "Owner#1", PartyQuest: true,
		GroupID:              group.ID,
		Objectives:           []contract.Objective{{ID: "go", Type: "go", Text: "Stand in Goldshire", Zone: "Elwynn Forest"}},
		AssignedCharacterIDs: []string{char.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	keeperQuest, err := store.CreateQuest(ctx, QuestInput{
		Title: "Stay", Description: "This one remains.", CreatedBy: "Owner#1", PartyQuest: true,
		GroupID:    keeper.ID,
		Objectives: []contract.Objective{{ID: "stay", Type: "go", Text: "Stand still", Zone: "Elwynn Forest"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateInvite(ctx, owner.ID, group.ID, "Mira", "Everlook", ""); err != nil {
		t.Fatal(err)
	}
	link, _, err := store.CreateJoinLink(ctx, owner.ID, group.ID, "gated", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	var requestID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO group_join_requests (link_id, group_id, player_id, status)
		VALUES ($1,$2,$3,'pending') RETURNING id::text`, link.ID, group.ID, member.ID).Scan(&requestID); err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO group_join_request_characters (request_id, character_id) VALUES ($1,$2)`, requestID, char.ID); err != nil {
		t.Fatal(err)
	}
	var shotID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO screenshots (content_type, bytes) VALUES ('image/png', decode('89504e47','hex')) RETURNING id::text`).Scan(&shotID); err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO progress (character_id, quest_id, quest_version, status, completed_at, screenshot_id)
		VALUES ($1,$2,1,'completed', now(), $3)`, char.ID, quest.ID, shotID); err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO adventure_log (player_id, character_id, quest_id, group_id, type, title, body)
		VALUES ($1,$2,$3,$4,'note','Kept','The log stays.')`, owner.ID, char.ID, quest.ID, group.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SetGroupWebhookMeta(ctx, owner.ID, group.ID, "https://example.com/hook",
		json.RawMessage(`{"discord_webhook_url":"https://discord.com/api/webhooks/1/token","alerts":["saga_completed"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsurePersonalGroup(ctx, owner.ID); err != nil {
		t.Fatal(err)
	}
	var personalID, personalSlug string
	if err := testPool.QueryRow(ctx, `
		SELECT id::text, slug FROM groups WHERE personal AND owner_player_id=$1`, owner.ID).Scan(&personalID, &personalSlug); err != nil {
		t.Fatal(err)
	}

	ownerAPI := apiClient{base: srv.URL, token: ownerToken, http: srv.Client()}
	memberAPI := apiClient{base: srv.URL, token: devToken(t, member.ID), http: srv.Client()}
	outsiderAPI := apiClient{base: srv.URL, token: outsiderToken, http: srv.Client()}
	adminAPI := apiClient{base: srv.URL, token: "admin-test", http: srv.Client()}

	var body contract.ErrorBody
	resp, err := memberAPI.do(http.MethodDelete, "/v1/groups/"+group.ID, map[string]string{"confirm_slug": group.Slug}, &body)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member delete %d %+v %v", statusOf(resp), body, err)
	}
	resp, err = outsiderAPI.do(http.MethodDelete, "/v1/groups/"+group.ID, map[string]string{"confirm_slug": group.Slug}, &body)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("outsider delete %d %+v %v", statusOf(resp), body, err)
	}
	if countQuery(t, `SELECT count(*) FROM groups WHERE id=$1`, group.ID) != 1 {
		t.Fatal("refused deletes removed the group")
	}

	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/"+group.ID, map[string]string{"confirm_slug": "not-friends"}, &body)
	if err != nil || resp.StatusCode != http.StatusBadRequest || body.Error != "invalid" {
		t.Fatalf("wrong confirm %d %+v %v", statusOf(resp), body, err)
	}
	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/"+group.ID, map[string]string{}, &body)
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty confirm %d %+v %v", statusOf(resp), body, err)
	}
	if countQuery(t, `SELECT count(*) FROM groups WHERE id=$1`, group.ID) != 1 {
		t.Fatal("bad confirm removed the group")
	}

	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/00000000-0000-4000-8000-000000000000", map[string]string{"confirm_slug": "missing"}, &body)
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing %d %+v %v", statusOf(resp), body, err)
	}
	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/no-such-slug", map[string]string{"confirm_slug": "no-such-slug"}, &body)
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing slug %d %+v %v", statusOf(resp), body, err)
	}

	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/"+personalID, map[string]string{"confirm_slug": personalSlug}, &body)
	if err != nil || resp.StatusCode != http.StatusBadRequest || body.Error != "invalid" {
		t.Fatalf("personal %d %+v %v", statusOf(resp), body, err)
	}
	if countQuery(t, `SELECT count(*) FROM groups WHERE id=$1`, personalID) != 1 {
		t.Fatal("personal group was deleted by its owner")
	}
	resp, err = outsiderAPI.do(http.MethodDelete, "/v1/groups/"+personalID, map[string]string{"confirm_slug": personalSlug}, &body)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("outsider personal %d %+v %v", statusOf(resp), body, err)
	}

	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/"+group.ID, map[string]string{"confirm_slug": "friends"}, nil)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("owner delete %d %v", statusOf(resp), err)
	}
	assertGroupGone(t, group.ID, quest.ID, shotID, requestID)
	if countQuery(t, `SELECT count(*) FROM groups WHERE webhook_url=$1`, "https://example.com/hook") != 0 {
		t.Fatal("webhook config survived")
	}
	if countQuery(t, `SELECT count(*) FROM groups WHERE webhook_meta::text LIKE '%discord_webhook_url%'`) != 0 {
		t.Fatal("discord alert config survived")
	}
	var logGroup, logQuest *string
	if err := testPool.QueryRow(ctx, `
		SELECT group_id::text, quest_id::text FROM adventure_log WHERE title='Kept'`).Scan(&logGroup, &logQuest); err != nil {
		t.Fatal(err)
	}
	if logGroup != nil || logQuest != nil {
		t.Fatalf("log still linked group=%v quest=%v", logGroup, logQuest)
	}
	if countQuery(t, `SELECT count(*) FROM players WHERE id=$1`, owner.ID) != 1 ||
		countQuery(t, `SELECT count(*) FROM characters WHERE id=$1`, char.ID) != 1 ||
		countQuery(t, `SELECT count(*) FROM quests WHERE id=$1`, keeperQuest.ID) != 1 ||
		countQuery(t, `SELECT count(*) FROM groups WHERE id=$1`, keeper.ID) != 1 {
		t.Fatal("delete removed rows that belong to other groups or to the player")
	}

	resp, err = ownerAPI.do(http.MethodDelete, "/v1/groups/"+side.Slug, map[string]string{"confirm_slug": side.Slug}, nil)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete by slug %d %v", statusOf(resp), err)
	}
	if countQuery(t, `SELECT count(*) FROM groups WHERE id=$1`, side.ID) != 0 {
		t.Fatal("slug delete left the group")
	}

	resp, err = adminAPI.do(http.MethodDelete, "/v1/admin/groups/"+personalID, nil, nil)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("admin personal %d %v", statusOf(resp), err)
	}
	if countQuery(t, `SELECT count(*) FROM groups WHERE id=$1`, personalID) != 0 ||
		countQuery(t, `SELECT count(*) FROM quests WHERE group_id=$1`, personalID) != 0 {
		t.Fatal("admin delete left the personal group or its sagas")
	}
}

func devToken(t *testing.T, playerID string) string {
	t.Helper()
	sess, err := NewStore(testPool).IssueSessionFor(context.Background(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	return sess.SessionToken
}

func countQuery(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func assertGroupGone(t *testing.T, groupID, questID, shotID, requestID string) {
	t.Helper()
	checks := []struct {
		q    string
		args []any
	}{
		{`SELECT count(*) FROM groups WHERE id=$1`, []any{groupID}},
		{`SELECT count(*) FROM group_members WHERE group_id=$1`, []any{groupID}},
		{`SELECT count(*) FROM group_invites WHERE group_id=$1`, []any{groupID}},
		{`SELECT count(*) FROM group_join_links WHERE group_id=$1`, []any{groupID}},
		{`SELECT count(*) FROM group_join_requests WHERE group_id=$1`, []any{groupID}},
		{`SELECT count(*) FROM group_join_request_characters WHERE request_id=$1`, []any{requestID}},
		{`SELECT count(*) FROM quests WHERE id=$1 OR group_id=$2`, []any{questID, groupID}},
		{`SELECT count(*) FROM quest_versions WHERE quest_id=$1`, []any{questID}},
		{`SELECT count(*) FROM quest_assignments WHERE quest_id=$1`, []any{questID}},
		{`SELECT count(*) FROM progress WHERE quest_id=$1`, []any{questID}},
		{`SELECT count(*) FROM screenshots WHERE id=$1`, []any{shotID}},
	}
	for _, c := range checks {
		if n := countQuery(t, c.q, c.args...); n != 0 {
			t.Fatalf("%s left %d rows", c.q, n)
		}
	}
}
