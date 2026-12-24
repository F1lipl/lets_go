package model

import "github.com/zeromicro/go-zero/core/stores/sqlx"

var _ UserContentInteractionModel = (*customUserContentInteractionModel)(nil)

type (
	// UserContentInteractionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customUserContentInteractionModel.
	UserContentInteractionModel interface {
		userContentInteractionModel
		withSession(session sqlx.Session) UserContentInteractionModel
	}

	customUserContentInteractionModel struct {
		*defaultUserContentInteractionModel
	}
)

// NewUserContentInteractionModel returns a model for the database table.
func NewUserContentInteractionModel(conn sqlx.SqlConn) UserContentInteractionModel {
	return &customUserContentInteractionModel{
		defaultUserContentInteractionModel: newUserContentInteractionModel(conn),
	}
}

func (m *customUserContentInteractionModel) withSession(session sqlx.Session) UserContentInteractionModel {
	return NewUserContentInteractionModel(sqlx.NewSqlConnFromSession(session))
}
