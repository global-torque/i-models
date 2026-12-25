package offers

import (
	"github.com/global-torque/go-common/orm/v2/pgtype"
)

// OfferComment is a generic comment attached through a Django content type.
type OfferComment struct {
	ID            int                `db:"id" json:"id" yaml:"id"`
	UserID        int                `db:"user_id" json:"user_id" yaml:"user_id"`
	ContentTypeID int                `db:"content_type_id" json:"content_type_id" yaml:"content_type_id"`
	ObjectID      string             `db:"object_id" json:"object_id" yaml:"object_id"`
	Comment       string             `db:"comment" json:"comment" yaml:"comment"`
	Related       CommentRelatedT    `db:"related" json:"related" yaml:"related"`
	Status        CommentStatusT     `db:"status" json:"status" yaml:"status"`
	ApprovedAt    pgtype.Timestamptz `db:"approved_at" json:"approved_at" yaml:"approved_at"`
	CreatedAt     pgtype.Timestamptz `db:"created_at" json:"created_at" yaml:"created_at"`
	UpdatedAt     pgtype.Timestamptz `db:"updated_at" json:"updated_at" yaml:"updated_at"`
}

func (model OfferComment) ToJSON() map[string]any {
	return map[string]any{
		"id":              model.ID,
		"user_id":         model.UserID,
		"content_type_id": model.ContentTypeID,
		"object_id":       model.ObjectID,
		"comment":         model.Comment,
		"related":         model.Related,
		"status":          model.Status,
		"approved_at":     model.ApprovedAt,
		"created_at":      model.CreatedAt,
		"updated_at":      model.UpdatedAt,
	}
}

func (model OfferComment) Fields() []string {
	return []string{
		"id", "user_id", "content_type_id", "object_id", "comment", "related", "status",
		"approved_at", "created_at", "updated_at",
	}
}

func (model OfferComment) Table() string {
	return "comment_comments"
}

func (model OfferComment) GetID() any {
	return model.ID
}
