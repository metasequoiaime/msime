package wire

import (
	"context"
	"encoding/json"
)

func resultEnvelope(value any, err error) []byte {
	if err != nil {
		return EncodeErr(err)
	}
	if raw, ok := value.(envelopeValue); ok {
		return raw
	}
	return EncodeOK(value)
}

func (c *Core) runWithPost(ctx context.Context, m method, job *Job, params json.RawMessage) (value any, err error) {
	value, err = run(ctx, m, job, params)
	if c.afterCall == nil {
		return value, err
	}
	defer func() {
		if recover() != nil {
			value, err = nil, Fail(CodeInternal, nil)
		}
	}()
	raw := c.afterCall(ctx, m.desc.Name, params, resultEnvelope(value, err))
	if _, parseErr := ParseEnvelope(raw); parseErr != nil {
		return nil, Fail(CodeInternal, nil)
	}
	return envelopeValue(raw), nil
}
