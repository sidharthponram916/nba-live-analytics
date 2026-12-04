package kafka

import (
	"strings"

	"github.com/twmb/franz-go/pkg/kgo"
)

const TopicEvents = "nba.pbp.events"

const GroupProcessor = "nba-processor"

const DefaultBrokers = "localhost:9092"

func NewClient(brokers string, opts ...kgo.Opt) (*kgo.Client, error) {
	all := append([]kgo.Opt{kgo.SeedBrokers(strings.Split(brokers, ",")...)}, opts...)
	return kgo.NewClient(all...)
}
