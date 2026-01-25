package model

import (
	"github.com/Twelveeee/self-feed/pkg/database"
)

// AutoMigrate
func AutoMigrate() error {
	return database.GormDB.AutoMigrate(&FeedSource{}, &Feed{})
}
