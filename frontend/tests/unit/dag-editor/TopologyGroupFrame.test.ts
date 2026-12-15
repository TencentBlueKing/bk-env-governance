import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import TopologyGroupFrame from '@/components/dag-editor/TopologyGroupFrame.vue';
import { TOPOLOGY_GROUP_TOGGLE_KEY } from '@/components/dag-editor/composables/topologyGroups';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

const frameData = {
  id: 'frame:group:component:mysql',
  displayName: 'MySQL',
  size: { width: 600, height: 200 },
  metadata: {
    topologyGroup: { id: 'group:component:mysql', count: 10, expanded: true, failedCount: 0, changedCount: 0, memberIds: [], statusCounts: [] },
  },
};

describe('拓扑展开框', () => {
  it('点击整条标题栏收起所在分组', async () => {
    const toggle = vi.fn();
    const cell = { getData: () => frameData, on: vi.fn(), off: vi.fn() };
    const wrapper = mount(TopologyGroupFrame, {
      global: { provide: { getNode: () => cell, [TOPOLOGY_GROUP_TOGGLE_KEY as symbol]: toggle } },
    });
    await wrapper.find('[data-testid="topology-group-collapse"]').trigger('click');
    expect(toggle).toHaveBeenCalledWith('group:component:mysql');
    wrapper.unmount();
  });
});
