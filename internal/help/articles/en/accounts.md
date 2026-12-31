# Accounts, sign-in problems and service permissions

## Do I need an ArcMD account?

You can create a local space, write notes and press F1 for help without registering an ArcMD account. If you see a sign-in prompt, check which service you just used. Keep passwords, keys and verification codes out of chat.

## The assistant or Cloud Sync cannot sign in

For the assistant, check the connection type in Settings → AI Q&A. A direct API connection uses the selected provider's key. Local agents have their own sign-in instructions. For Cloud Sync, check the provider, address and authorization in the plugin. Some providers require an app password. Use separate credentials for each service.

## Git asks for sign-in on pull or push

Open Version Control and check the remote address and Sign-in option. Confirm the access token is valid and has permission for that repository. For SSH, check that the matching public key is registered with your remote account. A public repository may allow anonymous pulls. Pushing usually requires authorization.
