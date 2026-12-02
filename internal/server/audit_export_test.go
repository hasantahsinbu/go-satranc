package server

import (
	"testing"

	"go-satranc/internal/storage"
)

func TestAuditOwnerBackupIncludesAllOwnedArticleRecords(t *testing.T) {
	archive := storage.BackupArchive{
		Version:     storage.BackupVersion,
		Tournaments: []storage.TournamentRecord{{ID: "owned-t", HostID: "owner"}, {ID: "other-t", HostID: "other"}},
		Articles:    []storage.Article{{ID: "owned-a", OwnerID: "owner"}, {ID: "other-a", OwnerID: "other"}},
		ArticleReactions: []storage.ArticleReaction{
			{ArticleID: "owned-a", UserID: "owner", Kind: "bookmark"},
			{ArticleID: "other-a", UserID: "other", Kind: "upvote"},
		},
		ArticleComments: []storage.ArticleComment{
			{ID: "owned-c", ArticleID: "owned-a", AuthorID: "owner"},
			{ID: "other-c", ArticleID: "other-a", AuthorID: "other"},
		},
	}
	filtered := filterBackupForOwner(archive, "owner")
	if len(filtered.Tournaments) != 1 || filtered.Tournaments[0].ID != "owned-t" ||
		len(filtered.Articles) != 1 || filtered.Articles[0].ID != "owned-a" ||
		len(filtered.ArticleReactions) != 1 || filtered.ArticleReactions[0].UserID != "owner" ||
		len(filtered.ArticleComments) != 1 || filtered.ArticleComments[0].ID != "owned-c" {
		t.Fatalf("owner filter dropped or leaked article data: %+v", filtered)
	}
	if err := storage.VerifyBackup(filtered); err != nil {
		t.Fatalf("filtered archive checksum invalid: %v", err)
	}
}
