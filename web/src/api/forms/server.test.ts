import { perfetchSingleFormById } from './server';
import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { dehydrate, QueryClient } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('@/api/config', () => ({ apiClient: vi.fn() }));

const mockedApiClient = vi.mocked(apiClient);
const queryKey = [queryKeys.singleForm, 'workspace-id', 'form-id'];

function createQueryClient() {
	return new QueryClient();
}

describe('perfetchSingleFormById', () => {
	beforeEach(() => {
		mockedApiClient.mockReset();
	});

	it('returns true and caches the form when the request succeeds', async () => {
		const response = { success: true, data: { id: 'form-id' } };
		mockedApiClient.mockResolvedValueOnce(response);
		const queryClient = createQueryClient();

		await expect(perfetchSingleFormById(queryClient, 'workspace-id', 'form-id')).resolves.toBe(true);
		expect(queryClient.getQueryData(queryKey)).toEqual(response);
	});

	it('returns false and leaves no error state to dehydrate when the request fails', async () => {
		mockedApiClient.mockRejectedValue(new Error('Request failed with status code 404'));
		const queryClient = createQueryClient();

		await expect(perfetchSingleFormById(queryClient, 'workspace-id', 'form-id')).resolves.toBe(false);
		expect(queryClient.getQueryCache().getAll()).toHaveLength(0);
		expect(dehydrate(queryClient).queries).toHaveLength(0);
	});
});
