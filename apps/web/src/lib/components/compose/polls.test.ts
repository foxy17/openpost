import { expect, it } from 'vitest';
import { pollAllowsMedia, resolvePollPreview, type SharedPoll } from './polls';

const field = (key: string, media_shapes?: string[]) => ({
	key,
	message_key: key,
	label: key,
	group: 'conversation' as const,
	control: key === 'poll_options' ? 'poll' : 'boolean',
	type: key === 'poll_options' ? 'textarea' : 'boolean',
	scope: 'segment' as const,
	required: false,
	media_shapes
});
const poll: SharedPoll = {
	question: 'Tea or coffee?',
	options: [
		{ id: 'a', text: 'Tea' },
		{ id: 'b', text: 'Coffee' }
	],
	duration_seconds: 86400,
	keep_open: true,
	destinations: { instagram: { mode: 'native' } }
};

it('lets a poll join media only where the network accepts both', () => {
	expect(pollAllowsMedia(field('poll_options', ['video']))).toBe(true);
	expect(pollAllowsMedia(field('poll_options', ['text', 'link']))).toBe(false);
	expect(pollAllowsMedia(field('poll_options'))).toBe(false);
});

it('puts an Instagram question in the caption and keeps voting open', () => {
	const fields = [field('poll_options', ['video']), field('poll_keep_open', ['video'])];
	expect(resolvePollPreview(poll, 'instagram', fields, 'Morning.', {})).toEqual({
		body: 'Morning.\n\nTea or coffee?',
		settings: { poll_options: 'Tea\nCoffee', poll_keep_open: true }
	});
});
