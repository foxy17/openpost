import { m } from '#lib/paraglide/messages.js';
import type { FieldSpec } from './fields';

/** Limits match step_options.go. An empty field keeps the server's default. */
export const aiTimeout = (max: number): FieldSpec => ({
	key: 'timeout',
	label: m.workflows_timeout(),
	numeric: true,
	authored: true,
	half: true,
	min: 1,
	max,
	placeholder: '90'
});

export const aiTextOptions = (): FieldSpec[] => [
	{
		key: 'model',
		label: m.image_ai_model(),
		authored: true,
		half: true,
		placeholder: m.workflows_ai_server_default()
	},
	{
		key: 'reasoning_effort',
		label: m.workflows_ai_reasoning_effort(),
		half: true,
		placeholder: m.common_none(),
		options: [
			{ value: 'none', label: m.common_none() },
			{ value: 'minimal', label: m.video_editor_gpu_option_minimal() },
			{ value: 'low', label: m.image_ai_quality_low() },
			{ value: 'medium', label: m.image_ai_quality_medium() },
			{ value: 'high', label: m.common_high() }
		]
	},
	{
		key: 'max_output_tokens',
		label: m.workflows_ai_output_limit(),
		numeric: true,
		authored: true,
		half: true,
		min: 1,
		max: 32768,
		placeholder: '2048'
	},
	aiTimeout(300)
];
