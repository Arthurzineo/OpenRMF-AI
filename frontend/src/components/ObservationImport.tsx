import { useState } from 'react';
import { parseObservation } from '../lib/evaluationImport';
export function ObservationImport({ monitor }: { monitor: boolean }) {
  const [raw, setRaw] = useState('');
  const [message, setMessage] = useState('');
  function fill(form: HTMLFormElement | null) {
    if (!form) return;
    try {
      const record = parseObservation(raw);
      const origin =
        'Source: ' + record.source + ' · Run: ' + record.run + '. ';
      const data: Record<string, string> = monitor
        ? {
            note:
              origin +
              record.version +
              ' · ' +
              record.dimension +
              ' · ' +
              record.metric +
              ': ' +
              record.result,
          }
        : {
            version: record.version,
            dimension: record.dimension,
            metric: record.metric,
            result: String(record.result),
            target: '',
            note: origin,
          };
      for (const [name, value] of Object.entries(data)) {
        const field = form.elements.namedItem(name);
        if (
          field instanceof HTMLInputElement ||
          field instanceof HTMLSelectElement ||
          field instanceof HTMLTextAreaElement
        )
          field.value = value;
      }
      setRaw('');
      setMessage(
        monitor
          ? 'Review the observation and add follow-up before saving.'
          : 'Check the fields, enter your own acceptance target and document limitations. Nothing has been saved.',
      );
    } catch {
      setMessage(
        'Invalid observation. Use one openrmf.observation.v1 JSON record, up to 8 KiB, without decisions or targets.',
      );
    }
  }
  return (
    <div>
      <label>
        External observation (optional)
        <textarea
          className="inp"
          placeholder="Paste observation JSON"
          maxLength={8192}
          value={raw}
          onChange={(e) => {
            setRaw(e.target.value);
            setMessage('');
          }}
        />
      </label>
      <button
        className="btn"
        type="button"
        disabled={!raw.trim()}
        onClick={(e) => fill(e.currentTarget.form)}
      >
        Replace draft with observation
      </button>
      {message && <p role="status">{message}</p>}
    </div>
  );
}
