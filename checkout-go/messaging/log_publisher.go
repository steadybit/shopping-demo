/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

package messaging

import "github.com/rs/zerolog/log"

// LogPublisher logs orders instead of publishing them, for an installation
// without a message broker (the chart's lite mode): checkout still answers,
// and no orders service consumes the orders anyway.
type LogPublisher struct{}

func (LogPublisher) Send(destination, contentType string, body []byte, ID string) error {
	log.Info().Str("destination", destination).Str("id", ID).Int("bytes", len(body)).Msg("No message broker configured, order logged only")
	return nil
}

func (LogPublisher) Close() error {
	return nil
}
