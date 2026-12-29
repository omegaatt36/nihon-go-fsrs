package japanese

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestEveryRolePlaySceneHasAMissionTopic(t *testing.T) {
	for _, scene := range domain.RolePlayScenarios() {
		if topic := missionTopics[scene.ID]; topic.Words == "" || topic.Pattern == "" {
			t.Errorf("scene %q has topic %+v, want words and a pattern", scene.ID, topic)
		}
	}
}
