/*
 * Copyright 2021 steadybit GmbH. All rights reserved.
 */

const injectFailure = require("@steadybit/failure-lambda");
const axios = require("axios");

const products = [
  {
    id: "118f5f84-6c3f-49fa-8c51-557aad443061",
    name: "Steadybit Hoodie",
    category: "FASHION",
    imageId: "hoodie",
    price: 69.99,
    availability: "AVAILABLE",
  },
  {
    id: "ad74d7e7-54f3-4936-a572-914fc60d5c4a",
    name: "Steadybit Sun Glasses",
    category: "FASHION",
    imageId: "sunglasses",
    price: 19.99,
    availability: "AVAILABLE",
  },
  {
    id: "949001dc-bd44-41e9-90c9-3820151d38b4",
    name: "Steadybit Socks",
    category: "FASHION",
    imageId: "socks",
    price: 9.99,
    availability: "AVAILABLE",
  },
];

const asyncHandler = injectFailure(async function (event, context) {
  let responseData = null;
  switch (event.httpMethod) {
    case "GET":
      if (event.path === "/remote-call") {
        const instance = axios.create({
          timeout: 3000,
        });
        const response = await instance.get(
          "https://raw.githubusercontent.com/steadybit/reliability-hub-db/main/index.json",
        );
        console.log(response.data);
        console.log(response.status);
        responseData = responseBuilder(
          response.status,
          JSON.stringify(response.data),
        );
      } else {
        responseData = successResponseBuilder(JSON.stringify(products));
      }
      break;
    default:
      responseData = notImplemented();
  }
  return responseData;
});

const callbackHandler = injectFailure(function (event, context, callback) {
  // Answers after the handler has returned, the case failure-lambda <= 0.6.0 loses the result of.
  setTimeout(
    () => callback(null, successResponseBuilder(JSON.stringify(products))),
    10,
  );
});

// Must not declare a third parameter: Node.js 24 rejects such handlers. It also passes no callback, so
// /callback only works up to Node.js 22.
exports.handler = function (event, context) {
  const handler = event.path === "/callback" ? callbackHandler : asyncHandler;
  return handler.apply(this, arguments);
};

const responseBuilder = (httpcode, body) => {
  return {
    statusCode: httpcode,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
    },
    body: body,
  };
};

const successResponseBuilder = (body) => {
  return responseBuilder(200, body);
};

const failureResponseBuilder = (statusCode, message) => {
  return responseBuilder(statusCode, JSON.stringify({ message: message }));
};

async function notImplemented() {
  return failureResponseBuilder(404, "Method not implemented!");
}
