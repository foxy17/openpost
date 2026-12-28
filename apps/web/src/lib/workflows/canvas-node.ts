import type { Box, Point } from './canvas-map';
import type { GraphNode, Port } from './graph';
import type { Round } from './run-facts';
import type { Side } from './wire-path';
import { m } from '#lib/paraglide/messages.js';

/** A point on the edge of a card where a line starts. */
export type NodePort = { id: Port; side: Side; at: Point; label?: string };

/** What a card can do. Anything left out is not possible here. */
export type NodeActions = {
	onselect: (event: MouseEvent) => void;
	onadd?: (port: Port) => void;
	onduplicate?: () => void;
	onremove?: () => void;
	onfold?: () => void;
	/** Runs a failed run again from this step. */
	onretry?: () => void;
};

export type CanvasNodeData = Omit<GraphNode, 'x' | 'y'> &
	NodeActions & {
		box: Box;
		enters: Omit<NodePort, 'id'>;
		ports: NodePort[];
		readonly: boolean;
		folded?: boolean;
		/** Nothing follows yet. */
		last: boolean;
		/** Selected together with other steps, or on its own. */
		active: boolean;
		/** How long the step took in the run on screen. */
		duration?: string;
		/** The run ended before this step. */
		unreached?: boolean;
		rounds?: { all: Round[]; shown: number; cost: string; onshow: (round: number) => void };
	};

export function addLabel(port: Port, route?: string): string {
	if (port === 'after') return m.workflows_add_after();
	if (route) return m.workflows_route_add_step({ route });
	return port === 'then' ? m.workflows_add_yes() : m.workflows_add_no();
}
