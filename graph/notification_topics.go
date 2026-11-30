package graph

import (
	"github.com/clinicmanager/graph/model"
	notificationmodel "github.com/clinicmanager/services/notification/model"
)

// toNotificationTopics converts catalog rows into the GraphQL shape. Lives
// outside schema.resolvers.go so gqlgen does not move it to the discard block.
func toNotificationTopics(topics []notificationmodel.Topic) []*model.NotificationTopic {
	out := make([]*model.NotificationTopic, 0, len(topics))
	for _, topic := range topics {
		out = append(out, &model.NotificationTopic{
			Module:      topic.Module,
			Action:      topic.Action,
			Label:       topic.Label,
			Description: topic.Description,
		})
	}
	return out
}
