// Shows the error on the sign-in page after a wrong token (/login?failed).
document.getElementById('failed').hidden = !/[?&]failed\b/.test(location.search);
