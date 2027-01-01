import type { DeskNow, SecurityNow } from './types'

/**
 * What to say when a source has never answered. Its numbers are all zero then,
 * and "0 threats" would be a promise nobody checked.
 */
export interface Silence { title: string; text: string }

const first = (name: string, error?: string): Silence =>
  error
    ? { title: `${name} is not answering`, text: `${error.replace(/[.\s]*$/, '')}. It is tried again by itself.` }
    : { title: `Reading ${name}`, text: 'The first read can take a minute or two.' }

export function securitySilence(s?: SecurityNow): Silence | null {
  if (!s || s.known) return null
  return s.configured ? first('SentinelOne', s.error) : { title: 'SentinelOne is not connected', text: 'Add S1_BASE_URL and S1_API_TOKEN to the .env file, then start this app again.' }
}

export function deskSilence(d?: DeskNow): Silence | null {
  if (!d || d.known) return null
  return d.configured ? first('Jira', d.error) : { title: 'Jira is not connected', text: 'It is set up in the current dashboard, and this page reads it from there.' }
}
