(function () {
    const form = document.querySelector('[data-auth-form]');
    if (!form) return;
    const message = form.querySelector('.form-message');
    const submit = form.querySelector('[type="submit"]');

    form.addEventListener('submit', async event => {
        event.preventDefault();
        message.textContent = '';
        submit.disabled = true;
        const values = Object.fromEntries(new FormData(form));
        try {
            let response = await fetch(form.dataset.endpoint, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(values),
            });
            let result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Something went wrong');

            if (form.dataset.endpoint === '/api/register') {
                response = await fetch('/api/login', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ email: values.email, password: values.password }),
                });
                result = await response.json();
                if (!response.ok) throw new Error(result.error || 'Account created. Please log in.');
            }
            window.TimeBankAuth.setToken('');
            window.location.assign('/me');
        } catch (error) {
            message.textContent = error.message;
            submit.disabled = false;
        }
    });
})();
