package pubsub

import "testing"

func TestSubscriptionURL(t *testing.T) {
	cases := map[string]string{
		"mem://thumbnails":                                          "mem://thumbnails?ackdeadline=2h",
		"mem://thumbnails?ackdeadline=5m":                           "mem://thumbnails?ackdeadline=5m",
		"nats://bravohome.thumbnails":                               "nats://bravohome.thumbnails?queue=bravohome-workers",
		"nats://bh.export?natsv2":                                   "nats://bh.export?natsv2=&queue=bravohome-workers",
		"nats://bh.export?queue=custom":                             "nats://bh.export?queue=custom",
		"awssqs://sqs.eu-west-1.amazonaws.com/1/q?region=eu-west-1": "awssqs://sqs.eu-west-1.amazonaws.com/1/q?region=eu-west-1",
	}
	for in, want := range cases {
		if got := subscriptionURL(in); got != want {
			t.Errorf("subscriptionURL(%q) = %q, want %q", in, got, want)
		}
	}
}
