import type {Agent} from '@/types';

export function agentStatus(agent: Agent) {
    return !agent.enabled ? 'disabled' : agent.status === 1 ? 'online' : 'offline';
}

export type AgentStatus = ReturnType<typeof agentStatus> | 'all';

export function filterAgents(agents: Agent[], keyword: string, tags: string[], status: AgentStatus) {
    const search = keyword.trim().toLowerCase();
    const counts = {all: 0, online: 0, offline: 0, disabled: 0};
    const rows = agents.filter(agent => {
        if (search && ![agent.name, agent.hostname, agent.ip, agent.ipv4, agent.ipv6, agent.remark]
            .some(value => value?.toLowerCase().includes(search))) return false;
        if (tags.length && !tags.some(tag => agent.tags?.includes(tag))) return false;

        const state = agentStatus(agent);
        counts.all++;
        counts[state]++;
        return status === 'all' || status === state;
    });
    return {rows, counts};
}
