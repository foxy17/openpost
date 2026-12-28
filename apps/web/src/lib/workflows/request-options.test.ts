import { expect, it } from 'vitest';
import { requestOptions } from './request-options';

const keys = (method: string) =>
	requestOptions({ method: { literal: method } }).map((field) => field.key);

it('offers retries only for requests that change nothing', () => {
	expect(keys('GET')).toEqual(['retries', 'on_error']);
	expect(keys('HEAD')).toEqual(['retries', 'on_error']);
	expect(keys('POST')).toEqual(['on_error']);
});
