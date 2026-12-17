// Response and analysis shapes owned by the forms API, not by the components that render them.
export type Analysis = { name: string; label: string; counts: Record<string, number>; shown?: number; answered?: number };
