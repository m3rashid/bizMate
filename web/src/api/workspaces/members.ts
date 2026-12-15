import type { WorkspaceMember } from '@/api/generated/contracts';

export type { WorkspaceMember };

// Picker options: emails stay private, so only colliding names get a short,
// non-sensitive id suffix that tells the members apart.
export function workspaceMemberOptions(members: WorkspaceMember[]) {
	const nameCounts = new Map<string, number>();
	for (const member of members) nameCounts.set(member.name, (nameCounts.get(member.name) ?? 0) + 1);
	return members.map((member) => ({
		label: (nameCounts.get(member.name) ?? 0) > 1 ? `${member.name} (${member.id.slice(0, 8)})` : member.name,
		value: member.id,
	}));
}
