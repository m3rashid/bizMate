'use client';

import { queryKeys } from '@/api/queryKeys';
import { ProjectFormModal } from '@/components/apps/projects/projectForm';
import { ProjectCard } from '@/components/apps/projects/projectCard';
import { Button } from '@/components/lib/button';
import { CardList } from '@/components/lib/cardList';
import { Project } from '@/utils/types';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ListProjects(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const [formOpen, setFormOpen] = useState(false);
	const [formProject, setFormProject] = useState<Project | null>(null);

	function openCreate() {
		setFormProject(null);
		setFormOpen(true);
	}

	function openEdit(project: Project) {
		setFormProject(project);
		setFormOpen(true);
	}

	return (
		<>
			<ProjectFormModal open={formOpen} setOpen={setFormOpen} workspaceId={props.workspaceId} project={formProject} />
			<CardList<Project>
				title={t('Projects')}
				description={t('Group tasks into projects and track them at a higher level')}
				paginateUrl={`/${props.workspaceId}/projects/all`}
				queryKeys={[queryKeys.projects]}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='projects'
				otherActions={
					<Button size='small' onClick={openCreate}>
						{t('New project')}
					</Button>
				}
				cardRenderer={(project) => (
					<ProjectCard {...project} workspaceId={props.workspaceId} onEdit={() => openEdit(project)} />
				)}
			/>
		</>
	);
}
