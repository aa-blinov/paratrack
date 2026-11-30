package web

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// auditRowTexts turns the codes a journal row keeps in its target and meta into
// the words a reader needs. Rows stay as they were written; the words are chosen
// at read time, so a row written before a label existed still reads the same way.
// The restore row lives in the trail of the workspace it restored, so its name is
// the workspace's current name.
func auditRowTexts(lang i18n.Lang, entry model.AuditEntry, names map[int64]string, teamID int64, teamName string) (target, detail string) {
	switch entry.Action {
	case "member.role":
		target = entry.Target
		if id, err := strconv.ParseInt(entry.Target, 10, 64); err == nil {
			if name, ok := names[id]; ok {
				target = name
			}
		}
		return target, roleLabel(lang, entry.Meta)
	case "auth.api_token_create", "auth.api_token_delete":
		// The token's name rides in meta. A revocation written before the name was
		// kept has none, and its row keeps the id it always had.
		if entry.Meta != "" {
			return entry.Meta, ""
		}
		return entry.Target, ""
	case "session.edit":
		// The meta is "field: before -> after". The field name is a column, so it
		// is read here as the person called it in the editor, and the arrow is the
		// one the screen uses; without this the row named the session and nothing
		// about the edit, which is the one thing the journal exists for.
		return entry.Target, sessionEditDetail(lang, entry.Meta)
	case "workspace.restore":
		id, err := strconv.ParseInt(strings.TrimPrefix(entry.Target, "team:"), 10, 64)
		if err != nil || id != teamID {
			return "", ""
		}
		return teamName, ""
	case "invoice.payment", "invoice.payment.allocate", "invoice.payment.batch.reverse":
		id := strings.TrimPrefix(entry.Target, "payment:")
		return fmt.Sprintf("%s #%s", i18n.T(lang, "inv.payments"), id), entry.Meta
	}
	// member.remove and invoice.delete already keep the name and the number as the
	// target; their meta holds a code and stays off the page.
	return entry.Target, ""
}

// sessionEditDetail writes one edit as "field: before → after" with the field's
// name in the reader's language. A value the workflow wrote in another shape is
// shown as it came, because a journal that hides what it cannot parse is worse
// than one that shows it raw.
func sessionEditDetail(lang i18n.Lang, meta string) string {
	field, rest, ok := strings.Cut(meta, ": ")
	if !ok {
		return meta
	}
	label := sessionFieldLabel(lang, field)
	if label == "" {
		return meta
	}
	return label + ": " + strings.ReplaceAll(rest, " -> ", " → ")
}

// sessionFieldLabel names the field an edit touched. An unknown field returns
// empty and the row keeps the code.
func sessionFieldLabel(lang i18n.Lang, field string) string {
	switch field {
	case "start_at":
		return i18n.T(lang, "audit.field.startAt")
	case "end_at":
		return i18n.T(lang, "audit.field.endAt")
	case "accumulated_seconds":
		return i18n.T(lang, "audit.field.duration")
	case "project_id":
		return i18n.T(lang, "audit.field.project")
	case "note":
		return i18n.T(lang, "audit.field.note")
	}
	return ""
}

// roleLabel names a role for the journal. An unknown role code is shown as it is.
func roleLabel(lang i18n.Lang, role string) string {
	switch role {
	case string(model.TeamRoleOwner):
		return i18n.T(lang, "team.roleOwner")
	case string(model.TeamRoleAdmin):
		return i18n.T(lang, "team.roleAdmin")
	case string(model.TeamRoleMember):
		return i18n.T(lang, "team.roleMember")
	case string(model.TeamRoleAccountant):
		return i18n.T(lang, "team.roleAccountant")
	case string(model.TeamRoleProjectManager):
		return i18n.T(lang, "team.roleProjectManager")
	}
	return role
}

// auditRoleTargets lists the members a role change was made for. Such a member
// may have left since, so their name is looked up with the journal's own labels.
func auditRoleTargets(list []model.AuditEntry) []int64 {
	var ids []int64
	for _, entry := range list {
		if entry.Action != "member.role" {
			continue
		}
		if id, err := strconv.ParseInt(entry.Target, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
