/** The guides people open for help. */
export const DOCS_URL = 'https://openpo.st/docs';

/** This modified version's source, offered to its users under AGPL-3.0 section 13. */
export const SOURCE_URL = 'https://github.com/foxy17/openpost/tree/custom';

const INTEGRATIONS_URL = `${DOCS_URL}/self-hosting/integrations`;

/** How the people who run a server turn a network on. */
export function networkSetupGuide(platform: string): string {
	return `${INTEGRATIONS_URL}/${platform === 'googlebusiness' ? 'google-business' : platform}`;
}

export function openDocs(url: string = DOCS_URL) {
	window.open(url, '_blank', 'noopener,noreferrer');
}
