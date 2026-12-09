package jobs

import "testing"

func TestNewMailWatchMayCoverTheWholeInbox(t *testing.T) {
	for _, trigger := range []AccountTrigger{{Kind: "new_mail", Connection: "gmail"}, {Kind: "new_mail", Connection: "gmail", Sender: "boss@example.com"}} {
		if err := trigger.Validate(); err != nil {
			t.Fatalf("%+v: %v", trigger, err)
		}
	}
	for _, trigger := range []AccountTrigger{{Kind: "new_mail", Connection: "gmail", Sender: "not an address"}, {Kind: "reply_by", Connection: "gmail"}, {Kind: "new_task", Connection: "todo", Resource: "p", Sender: "a@b.co"}} {
		if trigger.Validate() == nil {
			t.Fatalf("%+v should be rejected", trigger)
		}
	}
}
