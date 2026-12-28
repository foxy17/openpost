import { m } from '#lib/paraglide/messages.js';
import type { Step } from './api';
import type { FieldSpec } from './fields';

/** Limits match request_retry.go. Only requests that change nothing can be sent twice. */
export const requestOptions = (inputs: Step['inputs'] | undefined): FieldSpec[] => [
	...(inputs?.method?.literal === 'GET' || inputs?.method?.literal === 'HEAD'
		? [
				{
					key: 'retries',
					label: m.workflows_retries(),
					numeric: true,
					authored: true,
					half: true,
					min: 0,
					max: 5,
					placeholder: '0'
				}
			]
		: []),
	{
		key: 'on_error',
		label: m.workflows_on_error(),
		half: true,
		placeholder: m.workflows_repeat_stop(),
		options: [
			{ value: 'stop', label: m.workflows_repeat_stop() },
			{ value: 'continue', label: m.workflows_on_error_continue() }
		]
	}
];
