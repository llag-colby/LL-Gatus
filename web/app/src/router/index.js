import {createRouter, createWebHistory} from 'vue-router'
import Home from '@/views/Home'
import EndpointDetailRouter from "@/views/EndpointDetailRouter";
import SuiteDetails from '@/views/SuiteDetails';
import JiraDetails from '@/views/JiraDetails';
import S1Details from '@/views/S1Details';
import SiteOverview from '@/views/SiteOverview';
import SettingsView from '@/views/SettingsView';
import CommandWall from '@/views/CommandWall';

const routes = [
    {
        path: '/',
        name: 'Home',
        component: Home
    },
    {
        path: '/endpoints/:key',
        name: 'EndpointDetails',
        component: EndpointDetailRouter,
    },
    {
        // Whole-site drill-in (the Overall row on a location card). Keyed by
        // endpoint `name`, which is what groups endpoints into a site.
        path: '/sites/:name',
        name: 'SiteOverview',
        component: SiteOverview,
    },
    {
        path: '/suites/:key',
        name: 'SuiteDetails',
        component: SuiteDetails
    },
    {
        path: '/jira',
        name: 'Jira',
        component: JiraDetails
    },
    {
        // SentinelOne threat console. Threats are this product's tickets:
        // they carry an incident status, an analyst verdict and a mitigation
        // state, so the page is shaped like the service-desk board.
        path: '/s1',
        name: 'SentinelOne',
        component: S1Details
    },
    {
        // One-screen verdict across services, service desk and endpoints,
        // built for the fourth NOC monitor.
        path: '/wall',
        name: 'CommandWall',
        component: CommandWall
    },
    {
        // Which checks are paused, globally, plus a note on where the
        // per-browser preferences live.
        path: '/settings',
        name: 'Settings',
        component: SettingsView
    },
    {
        // Straight to the ping editor (change, add or remove IPs). The query
        // comes along: ?card= and ?row= fill in its add form.
        path: '/pings',
        redirect: (to) => ({ path: '/settings', query: { ...to.query, tab: 'targets' } })
    }
];

const router = createRouter({
    history: createWebHistory(process.env.BASE_URL),
    routes
});

export default router;
