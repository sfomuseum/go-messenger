package messenger

// Message represents a single message to be delivered by a `DeliveryAgent`.
type Message struct {
	// To is the recipient address, channel, or destination identifier.
	To string
	// From is the sender address or label.
	From string
	// Subject is the message subject or title.
	Subject string
	// Body is the message body content.
	Body string
	// ContentType is the optional MIME content type for email messages (for example "text/plain" or "text/html").
	// If empty, the email agent's configured default (or "text/html") is used.
	ContentType string
}
