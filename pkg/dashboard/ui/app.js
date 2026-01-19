const API_BASE = window.location.origin;

// State
const state = {
    models: [],
    currentModel: null,
    records: [],
    page: 1,
    limit: 20,
    total: 0
};

// Routing
function handleRoute() {
    const hash = window.location.hash || '#/';
    if (hash === '#/') {
        renderDashboard();
    } else if (hash.startsWith('#/model/')) {
        const parts = hash.split('/');
        const modelName = parts[2];
        const action = parts[3]; // create, edit
        
        if (action === 'create') {
            renderCreateForm(modelName);
        } else if (action === 'edit') {
            // TODO: Edit implementation
        } else {
            renderModelList(modelName);
        }
    }
}

window.addEventListener('hashchange', handleRoute);
window.addEventListener('load', init);

async function init() {
    await fetchModels();
    handleRoute();
}

async function fetchModels() {
    try {
        const res = await fetch(`${API_BASE}/api/models`, { method: 'POST' });
        const data = await res.json();
        if (data.success) {
            state.models = data.data.models;
            renderNav();
        }
    } catch (e) {
        console.error("Failed to fetch models", e);
    }
}

function renderNav() {
    const nav = document.getElementById('model-nav');
    nav.innerHTML = state.models.map(model => `
        <a href="#/model/${model}" class="nav-item ${state.currentModel === model ? 'active' : ''}">
            <span class="icon">📦</span> ${model}
        </a>
    `).join('');
}

// Views
function renderDashboard() {
    state.currentModel = null;
    renderNav(); // Update active state
    
    const container = document.getElementById('view-container');
    const tmpl = document.getElementById('tmpl-dashboard');
    container.innerHTML = '';
    container.appendChild(tmpl.content.cloneNode(true));

    document.getElementById('page-title').textContent = 'Dashboard Overview';
    document.getElementById('stat-models').textContent = state.models.length;
}

async function renderModelList(modelName) {
    state.currentModel = modelName;
    renderNav();

    const container = document.getElementById('view-container');
    const tmpl = document.getElementById('tmpl-model-list');
    container.innerHTML = '';
    container.appendChild(tmpl.content.cloneNode(true));

    document.getElementById('page-title').textContent = `${modelName} Records`;
    document.getElementById('list-model-name').textContent = modelName;
    
    document.getElementById('btn-create-record').onclick = () => {
        window.location.hash = `#/model/${modelName}/create`;
    };

    await loadRecords(modelName);
}

async function loadRecords(modelName) {
    const tbody = document.getElementById('table-body');
    const thead = document.getElementById('table-header');
    tbody.innerHTML = '<tr><td colspan="100%">Loading...</td></tr>';

    try {
        const res = await fetch(`${API_BASE}/api/list`, {
            method: 'POST',
            body: JSON.stringify({
                modelName: modelName,
                limit: state.limit,
                offset: (state.page - 1) * state.limit
            })
        });
        const json = await res.json();
        
        if (json.success) {
            state.records = json.data;
            state.total = json.meta?.pagination?.total || 0;
            
            renderTable(state.records);
        } else {
            tbody.innerHTML = `<tr><td colspan="100%" class="error">${json.error?.message || 'Error'}</td></tr>`;
        }
    } catch (e) {
        tbody.innerHTML = `<tr><td colspan="100%" class="error">Network Error</td></tr>`;
    }
}

function renderTable(records) {
    const tbody = document.getElementById('table-body');
    const thead = document.getElementById('table-header');
    
    if (records.length === 0) {
        tbody.innerHTML = '<tr><td colspan="100%">No records found</td></tr>';
        return;
    }

    // Dynamic headers based on first record
    const keys = Object.keys(records[0]).filter(k => k !== 'password'); // Hide password
    thead.innerHTML = keys.map(k => `<th>${k.toUpperCase()}</th>`).join('') + '<th>ACTIONS</th>';

    tbody.innerHTML = records.map(row => `
        <tr>
            ${keys.map(k => `<td>${formatValue(row[k])}</td>`).join('')}
            <td>
                <button class="btn-sm" onclick="deleteRecord('${state.currentModel}', '${row.id}')">Delete</button>
            </td>
        </tr>
    `).join('');
}

function formatValue(val) {
    if (val === null || val === undefined) return '<span class="text-xs text-secondary">NULL</span>';
    if (typeof val === 'object') return '<span class="text-xs">[Object]</span>';
    return String(val);
}

async function deleteRecord(modelName, id) {
    if (!confirm('Are you sure?')) return;
    
    try {
        const res = await fetch(`${API_BASE}/api/delete`, {
            method: 'POST',
            body: JSON.stringify({
                modelName: modelName,
                conditions: { id: parseInt(id) } // Assuming INT ID
            })
        });
        if (res.ok) {
            loadRecords(modelName);
        } else {
            alert('Delete failed');
        }
    } catch(e) {
        alert('Delete failed');
    }
}

function renderCreateForm(modelName) {
    const container = document.getElementById('view-container');
    const tmpl = document.getElementById('tmpl-model-form');
    container.innerHTML = '';
    container.appendChild(tmpl.content.cloneNode(true));

    document.getElementById('page-title').textContent = `Create New ${modelName}`;
    document.getElementById('form-title').textContent = `Create ${modelName}`;
    
    document.getElementById('btn-back').onclick = () => window.history.back();
    document.getElementById('btn-cancel').onclick = () => window.history.back();
    
    // Auto-generate form fields (naive implementation)
    // Ideally we would have schema metadata from API
    const form = document.getElementById('record-form');
    form.innerHTML = `
        <div class="form-group">
            <label>JSON Data</label>
            <textarea id="json-input" class="form-control" rows="10" 
                placeholder='{"name": "Value"}'></textarea>
            <small>Enter raw JSON for now (schema support coming soon)</small>
        </div>
    `;

    document.getElementById('btn-save').onclick = async () => {
        const jsonStr = document.getElementById('json-input').value;
        try {
            const data = JSON.parse(jsonStr);
            const res = await fetch(`${API_BASE}/api/create`, {
                method: 'POST',
                body: JSON.stringify({
                    modelName: modelName,
                    data: data
                })
            });
            const resp = await res.json();
            if (resp.success) {
                window.location.hash = `#/model/${modelName}`;
            } else {
                alert('Error: ' + resp.error?.message);
            }
        } catch (e) {
            alert('Invalid JSON');
        }
    };
}

// Utilities
document.getElementById('theme-toggle').onclick = () => {
    document.body.classList.toggle('dark-theme');
};
